package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
	"runtime"
	"strings"
	"fmt"

	"github.com/ai-devops/infra-agent/internal/config"
	"github.com/ai-devops/infra-agent/internal/identity"
	"github.com/ai-devops/infra-agent/internal/client"
	"github.com/ai-devops/infra-agent/internal/telemetry"
	"github.com/ai-devops/infra-agent/internal/commands"
	"github.com/ai-devops/infra-agent/internal/discovery"
	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/host"
	"go.opentelemetry.io/otel/trace"
)

func main() {
	log.Println("🚀 AI-DevOps Infra Agent (Go) starting...")

	// Parse flags
	configPath := flag.String("config", "configs/agent.yaml", "Path to config file")
	grpcAddr := flag.String("grpc", "localhost:9444", "Control Plane gRPC address")
	otlpEndpoint := flag.String("otlp", "localhost:4317", "OpenTelemetry OTLP endpoint")
	enableOtel := flag.Bool("enable-otel", true, "Enable OpenTelemetry")
	
	// TLS/mTLS flags
	enableMTLS := flag.Bool("enable-mtls", false, "Enable mTLS for gRPC")
	certFile := flag.String("cert", "/certs/clients/agent.pem", "Client certificate file")
	keyFile := flag.String("key", "/certs/clients/agent-key.pem", "Client private key file")
	caFile := flag.String("ca", "/certs/ca/ca.pem", "CA certificate file")
	
	flag.Parse()

	// Override from environment variables
	if env := os.Getenv("ENABLE_MTLS"); env != "" {
		*enableMTLS = (env == "true" || env == "1")
	}
	if env := os.Getenv("CERT_FILE"); env != "" {
		*certFile = env
	}
	if env := os.Getenv("KEY_FILE"); env != "" {
		*keyFile = env
	}
	if env := os.Getenv("CA_FILE"); env != "" {
		*caFile = env
	}

	// Load configuration
	_, err := config.LoadConfig(*configPath)
	if err != nil {
		log.Printf("⚠️  Failed to load config (using defaults): %v", err)
	}

	// Get system info
	hostname, _ := os.Hostname()
	hostInfo, _ := host.Info()
	cpuCount, _ := cpu.Counts(true)
	memInfo, _ := mem.VirtualMemory()

	log.Printf("   Hostname: %s", hostname)
	log.Printf("   Platform: %s", runtime.GOOS)
	log.Printf("   CPUs: %d", cpuCount)

	// Initialize OpenTelemetry
	telemetryConfig := &telemetry.TelemetryConfig{
		Enabled:        *enableOtel,
		OTLPEndpoint:   *otlpEndpoint,
		ServiceName:    "ai-devops-agent",
		ServiceVersion: "1.0.0-go",
		Hostname:       hostname,
	}

	otel, err := telemetry.NewTelemetry(telemetryConfig)
	if err != nil {
		log.Printf("⚠️  Failed to initialize OpenTelemetry: %v", err)
		otel = nil
	}

	if otel != nil {
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := otel.Shutdown(ctx); err != nil {
				log.Printf("Error shutting down telemetry: %v", err)
			}
		}()
	}

	// Generate CSR
	log.Println("🔑 Generating CSR...")
	agentIdentity, err := identity.GenerateCSR(hostname)
	if err != nil {
		log.Fatalf("Failed to generate CSR: %v", err)
	}
	log.Println("✅ CSR generated")

	// Connect to Control Plane via gRPC
	log.Printf("🔌 Connecting to Control Plane at %s...", *grpcAddr)
	
	var grpcClient *client.GRPCClient
	var err error
	
	if *enableMTLS {
		log.Println("🔒 Using mTLS for gRPC connection")
		grpcClient, err = client.NewGRPCClientWithMTLS(*grpcAddr, *certFile, *keyFile, *caFile)
		if err != nil {
			log.Fatalf("Failed to connect with mTLS: %v", err)
		}
		log.Println("✅ Connected with mTLS (TLS 1.3 + client certificate)")
	} else {
		log.Println("⚠️  Using insecure gRPC connection (no mTLS)")
		grpcClient, err = client.NewGRPCClient(*grpcAddr, false)
		if err != nil {
			log.Fatalf("Failed to connect: %v", err)
		}
	}
	
	defer grpcClient.Close()
	log.Println("✅ Connected to Control Plane")

	// Register agent
	log.Println("📝 Registering agent...")
	ctx := context.Background()
	
	// Trace registration
	var span trace.Span
	if otel != nil {
		ctx, span = otel.StartSpan(ctx, "agent.startup")
		defer span.End()
	}

	regCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	regReq := &agentv1.RegisterRequest{
		Hostname:     hostname,
		Platform:     runtime.GOOS,
		Architecture: runtime.GOARCH,
		OsName:       hostInfo.Platform,
		OsVersion:    hostInfo.PlatformVersion,
		AgentVersion: "1.0.0-go",
		CpuCount:     int32(cpuCount),
		MemoryTotal:  int64(memInfo.Total),
		Csr:          agentIdentity.CSR,
		Metadata:     map[string]string{},
	}

	regResp, err := grpcClient.Register(regCtx, regReq)
	if err != nil {
		log.Fatalf("Registration failed: %v", err)
	}

	log.Printf("✅ Agent registered: %s", regResp.AgentId)
	log.Printf("   Status: %s", regResp.Status)
	log.Printf("   Message: %s", regResp.Message)

	// Trace registration event
	if otel != nil {
		otel.TraceRegistration(ctx, regResp.AgentId)
	}

	if regResp.Status == "pending" {
		log.Println("⏳ Waiting for approval in Web UI...")
		log.Println("   Open: http://localhost:8443")
	}

	// Start command processor
	log.Println("🔄 Starting command processor...")
	// Extract host from grpc address and use port 8444 for HTTP
	grpcHost := *grpcAddr
	if idx := strings.Index(grpcHost, ":"); idx > 0 {
		grpcHost = grpcHost[:idx]
	}
	serverURL := fmt.Sprintf("http://%s:8444", grpcHost)
	cmdProcessor := commands.NewProcessor(regResp.AgentId, serverURL)
	go cmdProcessor.Start(ctx)

	// Start service discovery loop
	log.Println("🔍 Starting service discovery...")
	go func() {
		// Initial discovery
		services, err := discovery.DiscoverServices()
		if err != nil {
			log.Printf("⚠️  Initial service discovery failed: %v", err)
		} else {
			log.Printf("📦 Discovered %d services", len(services))
			if err := discovery.SyncServices(regResp.AgentId, serverURL, services); err != nil {
				log.Printf("⚠️  Failed to sync services: %v", err)
			}
		}

		// Periodic discovery every 5 minutes
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			services, err := discovery.DiscoverServices()
			if err != nil {
				log.Printf("⚠️  Service discovery failed: %v", err)
				continue
			}
			log.Printf("🔄 Re-discovered %d services", len(services))
			if err := discovery.SyncServices(regResp.AgentId, serverURL, services); err != nil {
				log.Printf("⚠️  Failed to sync services: %v", err)
			}
		}
	}()

	// Start heartbeat loop with telemetry
	log.Println("💓 Starting heartbeat loop...")
	go func() {
		ticker := time.NewTicker(time.Duration(regResp.ServerConfig.HeartbeatIntervalSeconds) * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			hbCtx, hbCancel := context.WithTimeout(context.Background(), 5*time.Second)
			
			// Trace heartbeat
			if otel != nil {
				otel.TraceHeartbeat(hbCtx, regResp.AgentId, "healthy")
			}

			req := &agentv1.HeartbeatRequest{
				AgentId: regResp.AgentId,
				Status:  "healthy",
			}

			resp, err := grpcClient.Heartbeat(hbCtx, req)
			if err != nil {
				log.Printf("Heartbeat failed: %v", err)
			} else {
				log.Printf("Heartbeat OK: %s", resp.Status)
			}

			hbCancel()
		}
	}()

	log.Println("✅ Agent running. Press Ctrl+C to stop.")

	// Wait for interrupt
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("🛑 Shutting down gracefully...")
	time.Sleep(1 * time.Second)
	log.Println("✅ Agent stopped")
}

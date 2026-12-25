package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/ai-devops/infra-agent/internal/client"
	"github.com/ai-devops/infra-agent/internal/config"
	"github.com/ai-devops/infra-agent/internal/identity"
	"github.com/ai-devops/infra-agent/internal/telemetry"
	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
	"go.opentelemetry.io/otel/trace"
)

var version = "dev"
var revision = "unknown"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version, revision)
		return
	}
	log.Println("🚀 UnifiedOps Infra Agent (Go) starting...")

	// Parse flags
	configPath := flag.String("config", "configs/agent.yaml", "Path to config file")
	grpcAddr := flag.String("grpc", "localhost:9444", "Control Plane gRPC address")
	otlpEndpoint := flag.String("otlp", "localhost:4317", "OpenTelemetry OTLP endpoint")
	enableOtel := flag.Bool("enable-otel", true, "Enable OpenTelemetry")
	dockerInventorySocket := flag.String("docker-inventory-socket", "", "Local Docker Unix socket for inventory (Linux)")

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
		ServiceName:    "unifiedops-agent",
		ServiceVersion: version,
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

	if !*enableMTLS {
		log.Fatal("Agent enrollment requires mTLS. Set ENABLE_MTLS=true and configure the certificates.")
	}
	grpcClient, err := client.NewGRPCClientWithMTLS(*grpcAddr, *certFile, *keyFile, *caFile, os.Getenv("AGENT_API_KEY"))
	if err != nil {
		log.Fatalf("Failed to configure mTLS connection: %v", err)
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
		if span != nil {
			defer span.End()
		}
	}

	regCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	regReq := &agentv1.RegisterRequest{
		Hostname:     hostname,
		Platform:     runtime.GOOS,
		Architecture: runtime.GOARCH,
		OsName:       hostInfo.Platform,
		OsVersion:    hostInfo.PlatformVersion,
		AgentVersion: version,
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
	}

	inventoryCtx, stopInventory := context.WithCancel(context.Background())
	defer stopInventory()
	sources := inventorySources{
		dockerSocket: *dockerInventorySocket,
		vmware:       configuredVMwareCollector(),
		snmp:         configuredSNMPCollector(),
	}
	go runInventory(inventoryCtx, grpcClient, regResp.GetAgentId(), 5*time.Minute, sources)
	if err := grpcClient.StartServiceRestarts(inventoryCtx, regResp.GetAgentId()); err != nil {
		log.Printf("Service restart polling disabled: %v", err)
	}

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
	stopInventory()

	log.Println("🛑 Shutting down gracefully...")
	time.Sleep(1 * time.Second)
	log.Println("✅ Agent stopped")
}

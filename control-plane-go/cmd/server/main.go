package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/ai-devops/control-plane/internal/api/grpc"
	"github.com/ai-devops/control-plane/internal/api/rest"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/ai-devops/control-plane/internal/telemetry"
	"github.com/ai-devops/control-plane/internal/tlsconfig"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	grpclib "google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

var version = "dev"
var revision = "unknown"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version, revision)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "check-ready" {
		if err := checkReady(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "bootstrap-admin" {
		if err := runBootstrapAdmin(os.Args[2:], os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	log.Println("🚀 UnifiedOps Control Plane starting...")

	// Load configuration
	config, err := loadConfig()
	if err != nil {
		log.Fatalf("Invalid server configuration: %v", err)
	}

	// Initialize OpenTelemetry
	telemetryConfig := &telemetry.Config{
		Enabled:        getEnvBool("ENABLE_OTEL", true),
		OTLPEndpoint:   getEnv("OTLP_ENDPOINT", "localhost:4317"),
		ServiceName:    "unifiedops-control-plane",
		ServiceVersion: version,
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

	// Initialize database
	db, err := database.NewDatabase(config.DatabaseURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()
	log.Println("✅ Database connected")

	// Initialize REST API
	router := chi.NewRouter()

	// Middleware
	router.Use(middleware.Logger)
	router.Use(middleware.Recoverer)
	router.Use(middleware.RequestID)
	router.Use(middleware.Timeout(60 * time.Second))
	if config.Production {
		router.Use(strictTransportSecurity)
	}
	router.Use(corsPolicy(config.AllowedOrigins))

	// OpenTelemetry HTTP instrumentation
	if otel != nil {
		router.Use(func(next http.Handler) http.Handler {
			return otelhttp.NewHandler(next, "http-request")
		})
	}

	// REST API routes
	restAPI := rest.NewAPI(db)
	restAPI.RegisterRoutes(router)
	log.Println("✅ REST API initialized")

	// Start HTTP server
	httpServer := &http.Server{
		Addr:    net.JoinHostPort(config.ListenHost, config.HTTPPort),
		Handler: router,
	}

	go func() {
		log.Printf("🌐 REST API listening on :%s", config.HTTPPort)

		if config.EnableTLS {
			// HTTPS with TLS (no mTLS for web UI)
			tlsConf, err := tlsconfig.HTTPServerConfig(config.TLSCertFile, config.TLSKeyFile)
			if err != nil {
				log.Fatalf("Failed to load TLS config: %v", err)
			}
			httpServer.TLSConfig = tlsConf

			log.Println("🔒 HTTPS enabled (TLS 1.3)")
			if err := httpServer.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
				log.Fatalf("HTTPS server error: %v", err)
			}
		} else {
			log.Println("⚠️  Running in HTTP mode (insecure)")
			if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Fatalf("HTTP server error: %v", err)
			}
		}
	}()

	// Start gRPC server with telemetry and mTLS
	lis, err := net.Listen("tcp", net.JoinHostPort(config.ListenHost, config.GRPCPort))
	if err != nil {
		log.Fatalf("Failed to listen on gRPC port: %v", err)
	}

	var grpcServer *grpc.Server

	if config.EnableTLS && config.EnableMTLS {
		// mTLS for agent authentication
		tlsConf, err := tlsconfig.ServerConfig(config.TLSCertFile, config.TLSKeyFile, config.TLSCAFile)
		if err != nil {
			log.Fatalf("Failed to load mTLS config: %v", err)
		}

		log.Println("🔒 gRPC mTLS enabled (TLS 1.3 + client certificate verification)")

		// Convert tls.Config to grpc.ServerOption
		creds := credentials.NewTLS(tlsConf)
		grpcServer = grpc.NewServerWithTLS(db, otel, grpclib.Creds(creds))
	} else {
		log.Println("⚠️  gRPC running without mTLS (insecure)")
		grpcServer = grpc.NewServerWithTelemetry(db, otel)
	}

	if keyFile := os.Getenv("UNIFIEDOPS_SERVICE_RESTART_SIGNING_KEY_FILE"); keyFile != "" {
		if !config.EnableTLS || !config.EnableMTLS || os.Getenv("UNIFIEDOPS_SERVICE_RESTART_REQUESTS") != "true" {
			log.Fatal("Service restart delivery requires mTLS and enabled restart requests")
		}
		if err := grpcServer.ConfigureServiceRestartSigning(keyFile); err != nil {
			log.Fatalf("Failed to load service restart signing key: %v", err)
		}
	}

	go func() {
		log.Printf("🔌 gRPC server listening on :%s", config.GRPCPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("gRPC server error: %v", err)
		}
	}()

	log.Println("✅ Control Plane started successfully!")

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("🛑 Shutting down gracefully...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("HTTP server shutdown error: %v", err)
	}

	grpcServer.GracefulStop()
	log.Println("✅ Control Plane stopped")
}

type Config struct {
	DatabaseURL    string
	RedisURL       string
	ListenHost     string
	HTTPPort       string
	GRPCPort       string
	Production     bool
	AllowedOrigins []string
	// TLS Configuration
	EnableTLS   bool
	TLSCertFile string
	TLSKeyFile  string
	TLSCAFile   string
	EnableMTLS  bool // mTLS for gRPC (agents)
}

func loadConfig() (*Config, error) {
	production, err := strconv.ParseBool(getEnv("PRODUCTION", "false"))
	if err != nil {
		return nil, fmt.Errorf("PRODUCTION must be a boolean")
	}
	origins, err := parseAllowedOrigins(os.Getenv("CORS_ALLOWED_ORIGINS"))
	if err != nil {
		return nil, err
	}
	config := &Config{
		DatabaseURL:    getEnv("DATABASE_URL", "postgresql://aidevops:pass@localhost:5432/aidevops"),
		RedisURL:       getEnv("REDIS_URL", "redis://:pass@localhost:6379/0"),
		ListenHost:     os.Getenv("LISTEN_HOST"),
		HTTPPort:       getEnv("HTTP_PORT", "8443"),
		GRPCPort:       getEnv("GRPC_PORT", "9443"),
		Production:     production,
		AllowedOrigins: origins,
		// TLS Configuration
		EnableTLS:   getEnvBool("ENABLE_TLS", false),
		TLSCertFile: getEnv("TLS_CERT_FILE", "/certs/server/server.pem"),
		TLSKeyFile:  getEnv("TLS_KEY_FILE", "/certs/server/server-key.pem"),
		TLSCAFile:   getEnv("TLS_CA_FILE", "/certs/ca/ca.pem"),
		EnableMTLS:  getEnvBool("ENABLE_MTLS", false),
	}
	if config.Production && (!config.EnableTLS || !config.EnableMTLS) {
		return nil, fmt.Errorf("PRODUCTION requires ENABLE_TLS=true and ENABLE_MTLS=true")
	}
	return config, nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		return value == "true" || value == "1"
	}
	return defaultValue
}

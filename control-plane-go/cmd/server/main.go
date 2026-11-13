package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ai-devops/control-plane/internal/api/grpc"
	"github.com/ai-devops/control-plane/internal/api/rest"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/ai-devops/control-plane/internal/telemetry"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

func main() {
	log.Println("🚀 AI-DevOps Control Plane starting...")

	// Load configuration
	config := loadConfig()

	// Initialize OpenTelemetry
	telemetryConfig := &telemetry.Config{
		Enabled:        getEnvBool("ENABLE_OTEL", true),
		OTLPEndpoint:   getEnv("OTLP_ENDPOINT", "localhost:4317"),
		ServiceName:    "ai-devops-control-plane",
		ServiceVersion: "1.0.0",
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
	router.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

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
		Addr:    fmt.Sprintf(":%s", config.HTTPPort),
		Handler: router,
	}

	go func() {
		log.Printf("🌐 REST API listening on :%s", config.HTTPPort)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	// Start gRPC server with telemetry
	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", config.GRPCPort))
	if err != nil {
		log.Fatalf("Failed to listen on gRPC port: %v", err)
	}

	grpcServer := grpc.NewServerWithTelemetry(db, otel)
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
	DatabaseURL string
	RedisURL    string
	HTTPPort    string
	GRPCPort    string
	JWTSecret   string
}

func loadConfig() *Config {
	return &Config{
		DatabaseURL: getEnv("DATABASE_URL", "postgresql://aidevops:pass@localhost:5432/aidevops"),
		RedisURL:    getEnv("REDIS_URL", "redis://:pass@localhost:6379/0"),
		HTTPPort:    getEnv("HTTP_PORT", "8443"),
		GRPCPort:    getEnv("GRPC_PORT", "9443"),
		JWTSecret:   getEnv("JWT_SECRET", "change-this-secret"),
	}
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

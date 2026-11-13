package telemetry

import (
	"context"
	"fmt"
	"log"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type TelemetryConfig struct {
	Enabled        bool
	OTLPEndpoint   string
	ServiceName    string
	ServiceVersion string
	Hostname       string
}

type Telemetry struct {
	config           *TelemetryConfig
	tracer           trace.Tracer
	provider         *sdktrace.TracerProvider
	metricsCollector *MetricsCollector
}

// NewTelemetry creates and initializes OpenTelemetry exporter
func NewTelemetry(config *TelemetryConfig) (*Telemetry, error) {
	if !config.Enabled {
		log.Println("📊 OpenTelemetry: Disabled")
		return &Telemetry{config: config}, nil
	}

	ctx := context.Background()

	// Create OTLP exporter
	client := otlptracegrpc.NewClient(
		otlptracegrpc.WithInsecure(),
		otlptracegrpc.WithEndpoint(config.OTLPEndpoint),
		otlptracegrpc.WithDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
	)

	exporter, err := otlptrace.New(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("failed to create OTLP exporter: %w", err)
	}

	// Create resource with service info
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(config.ServiceName),
			semconv.ServiceVersion(config.ServiceVersion),
			attribute.String("host.name", config.Hostname),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	// Create tracer provider
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)

	otel.SetTracerProvider(provider)

	tracer := provider.Tracer(config.ServiceName)

	// Initialize metrics collector
	metricsCollector, err := NewMetricsCollector(config, res)
	if err != nil {
		log.Printf("⚠️  Failed to create metrics collector: %v", err)
		metricsCollector = &MetricsCollector{enabled: false}
	}

	log.Printf("📊 OpenTelemetry: Enabled, exporting to %s", config.OTLPEndpoint)

	return &Telemetry{
		config:           config,
		tracer:           tracer,
		provider:         provider,
		metricsCollector: metricsCollector,
	}, nil
}

// Shutdown gracefully shuts down the telemetry provider
func (t *Telemetry) Shutdown(ctx context.Context) error {
	if t.metricsCollector != nil {
		if err := t.metricsCollector.Shutdown(ctx); err != nil {
			log.Printf("Error shutting down metrics: %v", err)
		}
	}
	if t.provider != nil {
		return t.provider.Shutdown(ctx)
	}
	return nil
}

// GetMetricsCollector returns the metrics collector
func (t *Telemetry) GetMetricsCollector() *MetricsCollector {
	return t.metricsCollector
}

// StartSpan creates a new span for tracing
func (t *Telemetry) StartSpan(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	if t.tracer == nil {
		return ctx, nil
	}
	return t.tracer.Start(ctx, name, trace.WithAttributes(attrs...))
}

// TraceRegistration traces agent registration
func (t *Telemetry) TraceRegistration(ctx context.Context, agentID string) {
	if t.tracer == nil {
		return
	}

	ctx, span := t.StartSpan(ctx, "agent.register",
		attribute.String("agent.id", agentID),
		attribute.String("agent.version", t.config.ServiceVersion),
	)
	defer span.End()

	span.AddEvent("Registration started")
	time.Sleep(10 * time.Millisecond) // Simulate work
	span.AddEvent("Registration completed")
}

// TraceHeartbeat traces heartbeat event
func (t *Telemetry) TraceHeartbeat(ctx context.Context, agentID string, status string) {
	if t.tracer == nil {
		return
	}

	ctx, span := t.StartSpan(ctx, "agent.heartbeat",
		attribute.String("agent.id", agentID),
		attribute.String("agent.status", status),
	)
	defer span.End()

	span.AddEvent("Heartbeat sent")
}

// TraceInventoryCollection traces inventory collection
func (t *Telemetry) TraceInventoryCollection(ctx context.Context, agentID string, itemCount int) {
	if t.tracer == nil {
		return
	}

	ctx, span := t.StartSpan(ctx, "agent.inventory.collect",
		attribute.String("agent.id", agentID),
		attribute.Int("inventory.item_count", itemCount),
	)
	defer span.End()

	span.AddEvent("Inventory collection started")
	time.Sleep(10 * time.Millisecond) // Simulate work
	span.AddEvent("Inventory collection completed")
}

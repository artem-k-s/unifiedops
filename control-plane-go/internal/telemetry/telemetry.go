package telemetry

import (
	"context"
	"fmt"
	"log"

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

type Config struct {
	Enabled        bool
	OTLPEndpoint   string
	ServiceName    string
	ServiceVersion string
}

type Telemetry struct {
	config   *Config
	tracer   trace.Tracer
	provider *sdktrace.TracerProvider
}

// NewTelemetry creates and initializes OpenTelemetry for Control Plane
func NewTelemetry(config *Config) (*Telemetry, error) {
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

	// Create resource
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(config.ServiceName),
			semconv.ServiceVersion(config.ServiceVersion),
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

	log.Printf("📊 OpenTelemetry: Enabled, exporting to %s", config.OTLPEndpoint)

	return &Telemetry{
		config:   config,
		tracer:   tracer,
		provider: provider,
	}, nil
}

// Shutdown gracefully shuts down the telemetry provider
func (t *Telemetry) Shutdown(ctx context.Context) error {
	if t.provider != nil {
		return t.provider.Shutdown(ctx)
	}
	return nil
}

// GetTracer returns the tracer
func (t *Telemetry) GetTracer() trace.Tracer {
	return t.tracer
}

// StartSpan creates a new span
func (t *Telemetry) StartSpan(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	if t.tracer == nil {
		return ctx, trace.SpanFromContext(ctx)
	}
	return t.tracer.Start(ctx, name, trace.WithAttributes(attrs...))
}

// TraceAgentRegistration traces agent registration
func (t *Telemetry) TraceAgentRegistration(ctx context.Context, agentID, hostname string) {
	if t.tracer == nil {
		return
	}

	_, span := t.StartSpan(ctx, "control-plane.agent.register",
		attribute.String("agent.id", agentID),
		attribute.String("agent.hostname", hostname),
	)
	defer span.End()

	span.AddEvent("Agent registered in database")
}

// TraceAgentHeartbeat traces agent heartbeat
func (t *Telemetry) TraceAgentHeartbeat(ctx context.Context, agentID, status string) {
	if t.tracer == nil {
		return
	}

	_, span := t.StartSpan(ctx, "control-plane.agent.heartbeat",
		attribute.String("agent.id", agentID),
		attribute.String("agent.status", status),
	)
	defer span.End()

	span.AddEvent("Heartbeat received")
}

// TraceDBQuery traces database query
func (t *Telemetry) TraceDBQuery(ctx context.Context, query string) {
	if t.tracer == nil {
		return
	}

	_, span := t.StartSpan(ctx, "control-plane.db.query",
		attribute.String("db.statement", query),
	)
	defer span.End()
}

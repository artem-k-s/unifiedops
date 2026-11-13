package telemetry

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/net"
	
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

type MetricsCollector struct {
	meter           metric.Meter
	meterProvider   *sdkmetric.MeterProvider
	cpuGauge        metric.Float64ObservableGauge
	memoryGauge     metric.Float64ObservableGauge
	diskGauge       metric.Float64ObservableGauge
	networkCounter  metric.Int64Counter
	enabled         bool
}

// NewMetricsCollector creates a new metrics collector with OpenTelemetry
func NewMetricsCollector(config *TelemetryConfig, res *resource.Resource) (*MetricsCollector, error) {
	if !config.Enabled {
		log.Println("📊 OpenTelemetry Metrics: Disabled")
		return &MetricsCollector{enabled: false}, nil
	}

	ctx := context.Background()

	// Create OTLP metrics exporter
	exporter, err := otlpmetricgrpc.New(ctx,
		otlpmetricgrpc.WithInsecure(),
		otlpmetricgrpc.WithEndpoint(config.OTLPEndpoint),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create OTLP metrics exporter: %w", err)
	}

	// Create meter provider
	meterProvider := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter,
			sdkmetric.WithInterval(10*time.Second),
		)),
	)

	otel.SetMeterProvider(meterProvider)
	meter := meterProvider.Meter(config.ServiceName)

	collector := &MetricsCollector{
		meter:         meter,
		meterProvider: meterProvider,
		enabled:       true,
	}

	// Register system metrics
	if err := collector.registerMetrics(); err != nil {
		return nil, fmt.Errorf("failed to register metrics: %w", err)
	}

	log.Printf("📊 OpenTelemetry Metrics: Enabled, exporting to %s", config.OTLPEndpoint)
	return collector, nil
}

// registerMetrics registers all system metrics
func (mc *MetricsCollector) registerMetrics() error {
	var err error

	// CPU Usage
	mc.cpuGauge, err = mc.meter.Float64ObservableGauge(
		"system.cpu.usage",
		metric.WithDescription("CPU usage percentage"),
		metric.WithUnit("%"),
	)
	if err != nil {
		return err
	}

	// Memory Usage
	mc.memoryGauge, err = mc.meter.Float64ObservableGauge(
		"system.memory.usage",
		metric.WithDescription("Memory usage percentage"),
		metric.WithUnit("%"),
	)
	if err != nil {
		return err
	}

	// Disk Usage
	mc.diskGauge, err = mc.meter.Float64ObservableGauge(
		"system.disk.usage",
		metric.WithDescription("Disk usage percentage"),
		metric.WithUnit("%"),
	)
	if err != nil {
		return err
	}

	// Network bytes
	mc.networkCounter, err = mc.meter.Int64Counter(
		"system.network.bytes",
		metric.WithDescription("Network bytes transferred"),
		metric.WithUnit("bytes"),
	)
	if err != nil {
		return err
	}

	// Register callbacks for gauges
	_, err = mc.meter.RegisterCallback(
		func(ctx context.Context, o metric.Observer) error {
			// CPU
			cpuPercent, err := cpu.Percent(0, false)
			if err == nil && len(cpuPercent) > 0 {
				o.ObserveFloat64(mc.cpuGauge, cpuPercent[0])
			}

			// Memory
			memInfo, err := mem.VirtualMemory()
			if err == nil {
				o.ObserveFloat64(mc.memoryGauge, memInfo.UsedPercent)
			}

			// Disk
			diskInfo, err := disk.Usage("/")
			if err == nil {
				o.ObserveFloat64(mc.diskGauge, diskInfo.UsedPercent)
			}

			return nil
		},
		mc.cpuGauge,
		mc.memoryGauge,
		mc.diskGauge,
	)

	return err
}

// RecordNetworkStats records network statistics
func (mc *MetricsCollector) RecordNetworkStats(ctx context.Context) {
	if !mc.enabled {
		return
	}

	netStats, err := net.IOCounters(false)
	if err != nil || len(netStats) == 0 {
		return
	}

	stats := netStats[0]
	mc.networkCounter.Add(ctx, int64(stats.BytesRecv), metric.WithAttributes())
	mc.networkCounter.Add(ctx, int64(stats.BytesSent), metric.WithAttributes())
}

// Shutdown gracefully shuts down the metrics provider
func (mc *MetricsCollector) Shutdown(ctx context.Context) error {
	if mc.meterProvider != nil {
		return mc.meterProvider.Shutdown(ctx)
	}
	return nil
}

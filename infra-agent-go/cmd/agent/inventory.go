package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/ai-devops/infra-agent/internal/client"
	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func inventorySnapshot(ctx context.Context, agentID string) (*agentv1.InventoryReport, error) {
	system, err := host.InfoWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read operating system: %w", err)
	}
	threads, err := cpu.CountsWithContext(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("read logical CPU count: %w", err)
	}
	memory, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read total memory: %w", err)
	}
	report := &agentv1.InventoryReport{
		AgentId: agentID, CollectedAt: timestamppb.Now(),
		Hardware: &agentv1.Hardware{CpuCount: int32(threads), MemoryTotal: int64(memory.Total)},
		OperatingSystem: &agentv1.OperatingSystem{
			Name: system.OS, Version: system.PlatformVersion,
			Kernel: system.KernelVersion, Architecture: system.KernelArch,
		},
	}
	return report, nil
}

func runInventory(ctx context.Context, conn *client.GRPCClient, agentID string, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		reportCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		report, err := inventorySnapshot(reportCtx, agentID)
		if err == nil {
			_, err = conn.ReportInventory(reportCtx, report)
		}
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("Inventory report failed: %v", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

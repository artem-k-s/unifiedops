package discovery

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"runtime"
	"strings"
)

// Service represents a discovered service
type Service struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Status      string `json:"status"`
	Enabled     bool   `json:"enabled"`
	Description string `json:"description"`
	ServiceType string `json:"service_type"`
}

// DiscoverServices discovers services based on the platform
func DiscoverServices(ctx context.Context) ([]Service, error) {
	if runtime.GOOS == "linux" {
		return discoverLinuxServices(ctx)
	} else if runtime.GOOS == "windows" {
		return discoverWindowsServices(ctx)
	}
	return nil, fmt.Errorf("unsupported platform: %s", runtime.GOOS)
}

type linuxUnit struct {
	Unit        string
	Active      string
	Sub         string
	Description string
}

func discoverLinuxServices(ctx context.Context) ([]Service, error) {
	args := []string{"list-units", "--type=service", "--all", "--no-pager", "--full"}
	data, err := commandOutput(ctx, "systemctl", append(args, "--output=json")...)
	var units []linuxUnit
	if err == nil && bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		units, err = decodeList[linuxUnit](ctx, data)
	} else if ctx.Err() == nil && !errors.Is(err, errIncomplete) {
		// Older systemd versions may ignore the JSON option.
		data, err = commandOutput(ctx, "systemctl", append(args, "--no-legend")...)
		if err == nil {
			for line := range strings.SplitSeq(string(data), "\n") {
				if len(line) > maxFieldBytes*4 {
					return nil, errIncomplete
				}
				fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "●"))
				if len(fields) == 0 {
					continue
				}
				if len(fields) < 4 || len(units) >= maxItems {
					return nil, errIncomplete
				}
				units = append(units, linuxUnit{fields[0], fields[2], fields[3], strings.Join(fields[4:], " ")})
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if len(units) == 0 {
		return nil, ctx.Err()
	}
	// A single query avoids spawning one subprocess per service.
	data, err = commandOutput(ctx, "systemctl", "list-unit-files", "--type=service", "--no-pager", "--no-legend", "--full")
	if err != nil {
		return nil, err
	}
	enabled := make(map[string]bool)
	for line := range strings.SplitSeq(string(data), "\n") {
		if len(line) > maxFieldBytes*4 {
			return nil, errIncomplete
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) < 2 || !strings.HasSuffix(fields[0], ".service") || len(enabled) >= maxItems || !validFields(fields[0]) {
			return nil, errIncomplete
		}
		enabled[fields[0]] = fields[1] == "enabled"
	}
	services := make([]Service, 0, len(units))
	for _, unit := range units {
		name, ok := strings.CutSuffix(unit.Unit, ".service")
		if !ok || strings.TrimSpace(name) == "" || unit.Active == "" || unit.Sub == "" || !validFields(name, unit.Description, unit.Active, unit.Sub) {
			return nil, errIncomplete
		}
		active, known := enabled[unit.Unit]
		if !known {
			if prefix, _, instance := strings.Cut(name, "@"); instance {
				active = enabled[prefix+"@.service"]
			}
		}
		services = append(services, Service{Name: name, DisplayName: unit.Description, Description: unit.Description,
			Status: mapLinuxStatus(unit.Active, unit.Sub), Enabled: active, ServiceType: "systemd"})
	}
	return services, ctx.Err()
}

// mapLinuxStatus maps systemd status to our standard status
func mapLinuxStatus(active, sub string) string {
	if active == "active" && sub == "running" {
		return "running"
	} else if active == "inactive" || sub == "dead" {
		return "stopped"
	} else if active == "failed" {
		return "failed"
	}
	return "unknown"
}

// discoverWindowsServices uses Get-Service to discover Windows services
func discoverWindowsServices(ctx context.Context) ([]Service, error) {
	// Set UTF-8 encoding BEFORE running Get-Service to prevent ??? in output
	psCommand := "$ErrorActionPreference='Stop'; [Console]::OutputEncoding = [System.Text.Encoding]::UTF8; ConvertTo-Json -InputObject @(Get-Service | Select-Object Name, DisplayName, Status, StartType) -Compress"

	output, err := commandOutput(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psCommand)
	if err != nil {
		return nil, err
	}

	// Trim any BOM or whitespace
	output = bytes.TrimPrefix(output, []byte{0xEF, 0xBB, 0xBF}) // Remove UTF-8 BOM if present
	output = bytes.TrimSpace(output)

	type windowsService struct {
		Name        string `json:"Name"`
		DisplayName string `json:"DisplayName"`
		Status      int    `json:"Status"`
		StartType   int    `json:"StartType"`
	}

	winServices, err := decodeList[windowsService](ctx, output)
	if err != nil {
		return nil, err
	}

	services := make([]Service, 0, len(winServices))
	for _, ws := range winServices {
		if strings.TrimSpace(ws.Name) == "" || ws.Status == 0 || !validFields(ws.Name, ws.DisplayName) {
			return nil, errIncomplete
		}
		status := mapWindowsStatus(ws.Status)
		enabled := ws.StartType == 2 // Automatic

		services = append(services, Service{
			Name:        ws.Name,
			DisplayName: ws.DisplayName,
			Status:      status,
			Enabled:     enabled,
			Description: ws.DisplayName,
			ServiceType: "windows-service",
		})
	}

	return services, ctx.Err()
}

// mapWindowsStatus maps Windows service status to our standard status
func mapWindowsStatus(status int) string {
	switch status {
	case 4: // Running
		return "running"
	case 1: // Stopped
		return "stopped"
	default:
		return "unknown"
	}
}

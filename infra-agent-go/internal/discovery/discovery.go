package discovery

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	// "net/http" // Commented out - not used in Phase 0 (service sync disabled)
	"os"
	"os/exec"
	"runtime"
	"strings"
	// "time" // Commented out - not used in Phase 0 (service sync disabled)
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
func DiscoverServices() ([]Service, error) {
	if runtime.GOOS == "linux" {
		return discoverLinuxServices()
	} else if runtime.GOOS == "windows" {
		return discoverWindowsServices()
	}
	return nil, fmt.Errorf("unsupported platform: %s", runtime.GOOS)
}

// discoverLinuxServices uses systemctl to discover services
func discoverLinuxServices() ([]Service, error) {
	cmd := exec.Command("systemctl", "list-units", "--type=service", "--all", "--no-pager", "--output=json")
	output, err := cmd.Output()
	if err != nil {
		// Fallback to simple list if JSON output not supported
		return discoverLinuxServicesSimple()
	}

	var units []struct {
		Unit        string `json:"unit"`
		Load        string `json:"load"`
		Active      string `json:"active"`
		Sub         string `json:"sub"`
		Description string `json:"description"`
	}

	if err := json.Unmarshal(output, &units); err != nil {
		return discoverLinuxServicesSimple()
	}

	services := make([]Service, 0, len(units))
	for _, unit := range units {
		if !strings.HasSuffix(unit.Unit, ".service") {
			continue
		}

		name := strings.TrimSuffix(unit.Unit, ".service")
		status := mapLinuxStatus(unit.Active, unit.Sub)
		enabled := isServiceEnabled(name)

		services = append(services, Service{
			Name:        name,
			DisplayName: unit.Description,
			Status:      status,
			Enabled:     enabled,
			Description: unit.Description,
			ServiceType: "systemd",
		})
	}

	return services, nil
}

// discoverLinuxServicesSimple is a fallback using plain text output
func discoverLinuxServicesSimple() ([]Service, error) {
	cmd := exec.Command("systemctl", "list-units", "--type=service", "--all", "--no-pager", "--no-legend")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(output), "\n")
	services := make([]Service, 0)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}

		unitName := fields[0]
		if !strings.HasSuffix(unitName, ".service") {
			continue
		}

		name := strings.TrimSuffix(unitName, ".service")
		load := fields[1]
		active := fields[2]
		sub := fields[3]
		description := ""
		if len(fields) > 4 {
			description = strings.Join(fields[4:], " ")
		}

		if load != "loaded" {
			continue
		}

		status := mapLinuxStatus(active, sub)
		enabled := isServiceEnabled(name)

		services = append(services, Service{
			Name:        name,
			DisplayName: description,
			Status:      status,
			Enabled:     enabled,
			Description: description,
			ServiceType: "systemd",
		})
	}

	return services, nil
}

// isServiceEnabled checks if a service is enabled
func isServiceEnabled(serviceName string) bool {
	cmd := exec.Command("systemctl", "is-enabled", serviceName)
	output, _ := cmd.Output()
	return strings.TrimSpace(string(output)) == "enabled"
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
func discoverWindowsServices() ([]Service, error) {
	// Set UTF-8 encoding BEFORE running Get-Service to prevent ??? in output
	psCommand := "[Console]::OutputEncoding = [System.Text.Encoding]::UTF8; Get-Service | Select-Object Name, DisplayName, Status, StartType | ConvertTo-Json -Compress"
	
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", psCommand)
	
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	
	// Trim any BOM or whitespace
	output = bytes.TrimPrefix(output, []byte{0xEF, 0xBB, 0xBF}) // Remove UTF-8 BOM if present
	output = bytes.TrimSpace(output)

	var winServices []struct {
		Name        string `json:"Name"`
		DisplayName string `json:"DisplayName"`
		Status      int    `json:"Status"`
		StartType   int    `json:"StartType"`
	}

	if err := json.Unmarshal(output, &winServices); err != nil {
		return nil, err
	}

	services := make([]Service, 0, len(winServices))
	for _, ws := range winServices {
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

	return services, nil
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

// SyncServices sends discovered services to Control Plane
func SyncServices(agentID, serverURL string, services []Service) error {
	// TEMPORARY Phase 0: Disable service sync until endpoint is fixed
	// TODO Phase 1: Re-enable after fixing Control Plane endpoint
	log.Printf("ℹ️  Service sync temporarily disabled (Phase 0)")
	return nil
	
	/* DISABLED FOR PHASE 0
	url := fmt.Sprintf("%s/api/v1/agents/%s/services/sync", serverURL, agentID)

	jsonData, err := json.Marshal(services)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	
	// Add API key from environment variable
	apiKey := getAPIKey()
	req.Header.Set("X-Agent-API-Key", apiKey)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to sync services: %s", resp.Status)
	}

	log.Printf("✅ Synced %d services to Control Plane", len(services))
	return nil
	*/
}

// getAPIKey retrieves API key from environment or uses default
func getAPIKey() string {
	apiKey := os.Getenv("AGENT_API_KEY")
	if apiKey == "" {
		return "aidevops_default_agent_key_change_me_in_production"
	}
	return apiKey
}
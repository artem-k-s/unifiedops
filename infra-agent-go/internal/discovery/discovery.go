package discovery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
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
	Load        string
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
				fields := strings.Fields(line)
				if len(fields) == 0 {
					continue
				}
				if fields[0] == "*" || fields[0] == "●" {
					fields = fields[1:]
				}
				if len(fields) < 4 || len(units) >= maxItems {
					return nil, errIncomplete
				}
				units = append(units, linuxUnit{fields[0], fields[1], fields[2], fields[3], strings.Join(fields[4:], " ")})
			}
		}
	}
	if err != nil {
		return nil, err
	}
	// list-units --all includes references to absent dependencies.
	// Validate before filtering so malformed or duplicate rows cannot disappear.
	seen := make(map[string]bool, len(units))
	present := units[:0]
	for _, u := range units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !validServiceID(u.Unit) || seen[u.Unit] || u.Load == "" || u.Active == "" || u.Sub == "" ||
			!validFields(u.Load, u.Active, u.Sub, u.Description) {
			return nil, errIncomplete
		}
		seen[u.Unit] = true
		if u.Load != "not-found" {
			present = append(present, u)
		}
	}
	units = present
	if len(units) == 0 {
		return nil, ctx.Err()
	}
	// Fetch the common case in one query. Templates do not establish instance state.
	data, err = commandOutput(ctx, "systemctl", "list-unit-files", "--type=service", "--no-pager", "--no-legend", "--full")
	if err != nil {
		return nil, err
	}
	states := make(map[string]string)
	for line := range strings.SplitSeq(string(data), "\n") {
		if len(line) > maxFieldBytes*4 {
			return nil, errIncomplete
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) < 2 || !strings.HasSuffix(fields[0], ".service") || len(states) >= maxItems || !validFields(fields[0], fields[1]) {
			return nil, errIncomplete
		}
		if _, duplicate := states[fields[0]]; duplicate {
			return nil, errIncomplete
		}
		states[fields[0]] = fields[1]
	}
	if err := resolveUnitStates(ctx, units, states); err != nil {
		return nil, err
	}
	services := make([]Service, 0, len(units))
	for _, unit := range units {
		name := strings.TrimSuffix(unit.Unit, ".service")
		active, known := unitEnabled(states[unit.Unit])
		if !known {
			return nil, errIncomplete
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

// Enabled describes explicit enablement, including runtime-only enablement.
// An unknown state cannot be represented by the existing protobuf bool.
func unitEnabled(state string) (enabled, known bool) {
	switch state {
	case "enabled", "enabled-runtime":
		return true, true
	case "disabled", "static", "masked", "masked-runtime", "indirect", "generated", "transient", "linked", "linked-runtime":
		return false, true
	default:
		return false, false
	}
}

func validServiceID(id string) bool {
	name, ok := strings.CutSuffix(id, ".service")
	return ok && name != "" && validFields(id) && !strings.ContainsAny(id, "*?[] \t\n\r/")
}

// systemctl quotes individual Names elements and doubles backslashes.
// Undo only that layer: a unit escape such as \x2d is part of the ID.
func decodeUnitNames(value string) (map[string]bool, error) {
	if !validFields(value) {
		return nil, errIncomplete
	}
	names := make(map[string]bool)
	for name := range strings.SplitSeq(value, " ") {
		if strings.HasPrefix(name, `"`) {
			var ok bool
			name, ok = strings.CutSuffix(name[1:], `"`)
			if !ok || strings.Contains(strings.ReplaceAll(name, `\\`, ""), `\`) {
				return nil, errIncomplete
			}
			name = strings.ReplaceAll(name, `\\`, `\`)
		}
		if !validServiceID(name) || len(name) > 255 || names[name] {
			return nil, errIncomplete
		}
		for _, c := range name {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(`:-_.@\`, c)) {
				return nil, errIncomplete
			}
		}
		names[name] = true
	}
	return names, nil
}

// Resolve missing entries (especially template instances) by exact unit ID.
// Bound the fallback so malformed output cannot induce unbounded process fan-out.
func resolveUnitStates(ctx context.Context, units []linuxUnit, states map[string]string) error {
	const batchSize = 128
	var missing []string
	type unitResponse struct {
		state string
		names map[string]bool
	}
	responses := make(map[string]unitResponse)
	owners := make(map[string]string)
	for _, u := range units {
		if !validServiceID(u.Unit) {
			return errIncomplete
		}
		if state, ok := states[u.Unit]; !ok || state == "alias" {
			if len(missing) >= batchSize*16 {
				return errIncomplete
			}
			missing = append(missing, u.Unit)
		}
	}
	for len(missing) > 0 {
		n := min(len(missing), batchSize)
		batch := missing[:n]
		missing = missing[n:]
		args := append([]string{"show", "--no-pager", "--property=Id,Names,UnitFileState", "--"}, batch...)
		data, err := commandOutput(ctx, "systemctl", args...)
		if err != nil {
			return err
		}
		counts := make(map[string]int, n)
		remaining := n
		for block := range strings.SplitSeq(strings.TrimRight(string(data), "\n"), "\n\n") {
			if err := ctx.Err(); err != nil {
				return err
			}
			var id, names, state string
			for line := range strings.SplitSeq(block, "\n") {
				key, value, ok := strings.Cut(line, "=")
				if !ok || value == "" || !validFields(value) {
					return errIncomplete
				}
				switch {
				case key == "Id" && id == "":
					id = value
				case key == "Names" && names == "":
					names = value
				case key == "UnitFileState" && state == "":
					state = value
				default:
					return errIncomplete
				}
			}
			if _, known := unitEnabled(state); !known || !validServiceID(id) || remaining == 0 {
				return errIncomplete
			}
			remaining--
			if names == "" {
				names = id
			}
			members, err := decodeUnitNames(names)
			if err != nil || !members[id] {
				return errIncomplete
			}
			if previous, ok := responses[id]; ok {
				if previous.state != state || !maps.Equal(previous.names, members) {
					return errIncomplete
				}
			} else {
				for name := range members {
					if owners[name] != "" {
						return errIncomplete
					}
					owners[name] = id
				}
				responses[id] = unitResponse{state, members}
			}
			counts[id]++
		}
		// show emits one block per argument, even for aliases sharing an Id.
		// Match by membership and multiplicity, independent of output order.
		for _, name := range batch {
			id := owners[name]
			if counts[id] == 0 || (name != id && states[name] != "alias") {
				return errIncomplete
			}
			counts[id]--
			states[name] = responses[id].state
		}
	}
	return ctx.Err()
}

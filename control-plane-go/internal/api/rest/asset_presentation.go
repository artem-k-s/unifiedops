package rest

import (
	"bytes"
	"encoding/json"
	"strconv"

	"github.com/ai-devops/control-plane/internal/database"
)

type assetProperty struct {
	Label  string
	Values []string
}

type assetPropertySpec struct{ Label, Key string }

var assetPropertySpecs = map[string][]assetPropertySpec{
	"service": {
		{"Display name", "display_name"}, {"Service type", "type"}, {"Status", "status"}, {"Starts automatically", "enabled"},
	},
	"installed_package": {
		{"Version", "version"}, {"Architecture", "architecture"}, {"Package source", "source"},
	},
	"network_interface": {
		{"Up", "up"}, {"Hardware address", "hardware_address"}, {"MTU", "mtu"}, {"IP addresses and prefixes", "addresses"},
	},
	"docker_engine": {
		{"Version", "version"}, {"API version", "api_version"}, {"Operating system", "operating_system"}, {"Architecture", "architecture"},
	},
	"docker_container": {
		{"Container ID", "id"}, {"Names", "names"}, {"State", "state"}, {"Image", "image_reference"}, {"Image ID", "image_id"},
	},
	"docker_image": {
		{"Configuration ID", "id"}, {"Tags", "repo_tags"}, {"Repository digests", "repo_digests"}, {"Size (bytes)", "size_bytes"},
	},
	"vmware_vcenter": {
		{"Instance UUID", "instance_id"}, {"Version", "version"}, {"Build", "build"},
	},
	"vmware_host": {
		{"Managed object ID", "id"}, {"Connection state", "connection_state"}, {"Version", "version"},
		{"CPU threads", "cpu_threads"}, {"Memory (bytes)", "memory_bytes"},
	},
	"vmware_vm": {
		{"Managed object ID", "id"}, {"Power state", "power_state"}, {"Host object ID", "host_id"},
		{"vCPUs", "cpu_count"}, {"Memory (MiB)", "memory_mib"},
	},
	"snmp_device": {
		{"Engine ID", "engine_id"}, {"Description", "description"}, {"System object ID", "system_oid"},
	},
	"snmp_interface": {
		{"Interface index", "index"}, {"Description", "description"}, {"Interface type (IANA)", "type"}, {"MTU", "mtu"},
		{"Hardware address", "hardware_address"}, {"Administrative status", "admin_status"}, {"Operational status", "oper_status"},
	},
}

var assetHostHardware = []assetPropertySpec{
	{"Manufacturer", "manufacturer"}, {"Model", "model"}, {"Logical CPUs", "cpu_count"}, {"CPU model", "cpu_model"},
	{"Memory (bytes)", "memory_total"},
}

var assetHostOS = []assetPropertySpec{
	{"Operating system", "name"}, {"OS version", "version"}, {"Kernel", "kernel"}, {"Architecture", "architecture"},
}

func assetProperties(asset database.AssetDetail) ([]assetProperty, error) {
	var attributes map[string]any
	decoder := json.NewDecoder(bytes.NewReader(asset.Attributes))
	decoder.UseNumber()
	if err := decoder.Decode(&attributes); err != nil {
		return nil, err
	}
	if asset.Kind == "host" {
		hardware, _ := attributes["hardware"].(map[string]any)
		system, _ := attributes["operating_system"].(map[string]any)
		fields := appendAssetProperties(nil, system, assetHostOS)
		return appendAssetProperties(fields, hardware, assetHostHardware), nil
	}
	if attributes != nil {
		// Protobuf JSON omits false. These fields are still known for an observed object.
		if asset.Kind == "service" && attributes["enabled"] == nil {
			attributes["enabled"] = false
		}
		if asset.Kind == "network_interface" && attributes["up"] == nil {
			attributes["up"] = false
		}
	}
	return appendAssetProperties(nil, attributes, assetPropertySpecs[asset.Kind]), nil
}

func appendAssetProperties(fields []assetProperty, attributes map[string]any, specs []assetPropertySpec) []assetProperty {
	for _, spec := range specs {
		raw := attributes[spec.Key]
		items, ok := raw.([]any)
		if !ok {
			items = []any{raw}
		}
		var values []string
		for _, item := range items {
			var value string
			switch typed := item.(type) {
			case string:
				value = typed
			case json.Number:
				value = typed.String()
			case bool:
				value = strconv.FormatBool(typed)
			}
			if value != "" {
				values = append(values, value)
			}
		}
		if len(values) > 0 {
			fields = append(fields, assetProperty{spec.Label, values})
		}
	}
	return fields
}

func assetTypeLabel(value string) string {
	for _, kind := range assetKinds {
		if kind.Value == value {
			return kind.Label
		}
	}
	return value
}

var relationshipLabels = map[string][2]string{
	"hosts_service":          {"Runs service", "Runs on"},
	"has_installed_package":  {"Has installed package", "Installed on"},
	"has_network_interface":  {"Has network interface", "Interface of"},
	"has_docker_engine":      {"Has Docker engine", "Engine on"},
	"hosts_docker_container": {"Runs container", "Runs on"},
	"has_docker_image":       {"Has image", "Image on"},
	"uses_docker_image":      {"Uses image", "Used by container"},
	"observes_vcenter":       {"Observes vCenter", "Observed by gateway"},
	"manages_vmware_host":    {"Manages ESXi host", "Managed by"},
	"manages_vmware_vm":      {"Manages virtual machine", "Managed by"},
	"hosts_vmware_vm":        {"Runs virtual machine", "Runs on"},
	"observes_snmp_device":   {"Observes SNMP device", "Observed by gateway"},
	"has_snmp_interface":     {"Has SNMP interface", "Interface of"},
}

func relationshipLabel(edge database.AssetRelationship) string {
	labels, found := relationshipLabels[edge.Kind]
	if !found {
		return edge.Kind
	}
	if edge.Direction == "incoming" {
		return labels[1]
	}
	return labels[0]
}

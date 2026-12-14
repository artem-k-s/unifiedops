package discovery

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
)

type Interface struct {
	Name            string
	HardwareAddress string
	MTU             int
	Up              bool
	Addresses       []string
}

// DiscoverNetworkInterfaces reads local operating-system interface metadata.
func DiscoverNetworkInterfaces(ctx context.Context) ([]Interface, error) {
	adapters, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	if len(adapters) > maxItems {
		return nil, errIncomplete
	}
	total := 0
	interfaces := make([]Interface, 0, len(adapters))
	for _, adapter := range adapters {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if adapter.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := adapter.Addrs()
		if err != nil {
			return nil, fmt.Errorf("read interface addresses: %w", err)
		}
		total += len(addrs)
		if total > maxItems || !validFields(adapter.Name) {
			return nil, errIncomplete
		}
		interfaces = append(interfaces, Interface{
			Name: adapter.Name, HardwareAddress: adapter.HardwareAddr.String(), MTU: adapter.MTU,
			Up: adapter.Flags&net.FlagUp != 0, Addresses: normalizeInterfaceAddresses(addrs),
		})
	}
	return interfaces, ctx.Err()
}

func normalizeInterfaceAddresses(addresses []net.Addr) []string {
	cidrs := make([]string, 0, len(addresses))
	for _, address := range addresses {
		if address == nil {
			continue
		}
		if prefix, err := netip.ParsePrefix(address.String()); err == nil {
			cidrs = append(cidrs, prefix.String())
			continue
		}
		if ip, err := netip.ParseAddr(address.String()); err == nil {
			ip = ip.WithZone("").Unmap()
			cidrs = append(cidrs, netip.PrefixFrom(ip, ip.BitLen()).String())
		}
	}
	slices.Sort(cidrs)
	return slices.Compact(cidrs)
}

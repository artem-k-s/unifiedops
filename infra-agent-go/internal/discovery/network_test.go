package discovery

import (
	"net"
	"slices"
	"testing"
)

func TestNormalizeInterfaceAddresses(t *testing.T) {
	addresses := []net.Addr{
		&net.IPNet{IP: net.ParseIP("192.0.2.9"), Mask: net.CIDRMask(24, 32)},
		&net.IPNet{IP: net.ParseIP("2001:db8::4"), Mask: net.CIDRMask(64, 128)},
		&net.IPAddr{IP: net.ParseIP("fe80::a"), Zone: "test-iface"},
		&net.IPNet{IP: net.ParseIP("192.0.2.9"), Mask: net.CIDRMask(24, 32)},
		nil,
	}
	want := []string{"192.0.2.9/24", "2001:db8::4/64", "fe80::a/128"}
	if got := normalizeInterfaceAddresses(addresses); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

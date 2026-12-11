package runtime

import (
	"net"
	"strings"
	"testing"
)

func TestDiscoverySelectsActiveLowestMetricDefaultInterface(t *testing.T) {
	routes := `Iface Destination Gateway Flags RefCnt Use Metric Mask MTU Window IRTT
eth9 00000000 0100000A 0000 0 0 1 00000000 0 0 0
eth8 00000000 0100000A 0201 0 0 1 00000000 0 0 0
eth0 00000000 0100000A 0003 0 0 100 00000000 0 0 0
eth1 00000000 0100000A 0003 0 0 10 00000000 0 0 0
eth2 0000000A 00000000 0001 0 0 0 00FFFFFF 0 0 0
`
	if got := defaultIPv4Interface(strings.NewReader(routes)); got != "eth1" {
		t.Fatalf("selected %q instead of active lowest metric default", got)
	}
	if got := defaultIPv4Interface(strings.NewReader("Iface Destination Gateway Flags RefCnt Use Metric Mask\n")); got != "" {
		t.Fatal("invented default interface", got)
	}
}

func TestDiscoveryIPv4Fallback(t *testing.T) {
	parse := func(s string) net.Addr {
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		ip, _, _ := net.ParseCIDR(s)
		n.IP = ip
		return n
	}
	addrs := []net.Addr{parse("::1/128"), parse("127.0.0.1/8"), parse("169.254.1.2/16"), parse("192.0.2.10/24")}
	if got := interfaceIPv4(addrs); got != "192.0.2.10" {
		t.Fatal("wrong IPv4", got)
	}
	if got := interfaceIPv4(addrs[:3]); got != "" {
		t.Fatal("expected hostname-only fallback", got)
	}
	if _, _, err := DiscoverOrigins(0); err == nil {
		t.Fatal("accepted invalid discovered port")
	}
}

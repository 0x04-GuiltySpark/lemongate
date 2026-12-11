package runtime

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/0x04-GuiltySpark/lemongate/internal/origin"
)

// DiscoverOrigins snapshots this network namespace's hostname/default IPv4 route.
// Missing routes or addresses are optional; the hostname remains usable by itself.
func DiscoverOrigins(port int) (string, []string, error) {
	host, err := os.Hostname()
	if err != nil {
		return "", nil, fmt.Errorf("read hostname: %w", err)
	}
	primary, err := origin.Normalize("https://" + net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return "", nil, err
	}
	route, err := os.Open("/proc/net/route")
	if err != nil {
		return primary, nil, nil
	}
	defer route.Close()
	device := defaultIPv4Interface(route)
	if device == "" {
		return primary, nil, nil
	}
	iface, err := net.InterfaceByName(device)
	if err != nil || iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
		return primary, nil, nil
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return primary, nil, nil
	}
	ip := interfaceIPv4(addrs)
	if ip == "" {
		return primary, nil, nil
	}
	alias, err := origin.Normalize("https://" + net.JoinHostPort(ip, strconv.Itoa(port)))
	if err != nil {
		return "", nil, err
	}
	if alias == primary {
		return primary, nil, nil
	}
	return primary, []string{alias}, nil
}

func defaultIPv4Interface(r io.Reader) string {
	scanner := bufio.NewScanner(r)
	var selected string
	var best uint64
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 8 || fields[1] != "00000000" || fields[7] != "00000000" {
			continue
		}
		flags, err := strconv.ParseUint(fields[3], 16, 32)
		if err != nil || flags&1 == 0 || flags&0x200 != 0 {
			continue
		}
		metric, err := strconv.ParseUint(fields[6], 10, 64)
		if err != nil {
			continue
		}
		if selected == "" || metric < best {
			selected, best = fields[0], metric
		}
	}
	if scanner.Err() != nil {
		return ""
	}
	return selected
}

func interfaceIPv4(addrs []net.Addr) string {
	for _, addr := range addrs {
		ip, _, err := net.ParseCIDR(addr.String())
		if err == nil && ip.To4() != nil && ip.IsGlobalUnicast() {
			return ip.To4().String()
		}
	}
	return ""
}

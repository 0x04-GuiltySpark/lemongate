// Package origin validates the explicit HTTPS authorities served by LemonGate.
package origin

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Normalize accepts one exact HTTPS origin and returns its browser form.
// Wildcards and unspecified addresses cannot identify a certificate or a site.
func Normalize(value string) (string, error) {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" || strings.Contains(value, "#") {
		return "", errors.New("origin must be an HTTPS origin without path, query, fragment or credentials")
	}
	if strings.ContainsAny(u.Host, "{}\n\r\t\\\" ,%") {
		return "", errors.New("invalid origin host")
	}
	host := strings.ToLower(u.Hostname())
	ip := net.ParseIP(host)
	if ip != nil {
		if ip.IsUnspecified() || ip.IsMulticast() || ip.Equal(net.IPv4bcast) {
			return "", errors.New("origin must identify a specific unicast address")
		}
		host = ip.String()
	} else {
		if host == "" || len(host) > 253 || strings.Contains(host, ":") || strings.HasPrefix(u.Host, "[") {
			return "", errors.New("invalid origin host")
		}
		labels := strings.Split(host, ".")
		last := labels[len(labels)-1]
		if _, err := strconv.ParseUint(last, 10, 64); err == nil {
			return "", errors.New("origin must use a canonical IP address or DNS name")
		}
		if strings.HasPrefix(last, "0x") {
			if _, err := strconv.ParseUint(last[2:], 16, 64); err == nil {
				return "", errors.New("origin must use a canonical IP address or DNS name")
			}
		}
		for _, label := range labels {
			if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return "", errors.New("invalid origin DNS name")
			}
			for _, ch := range label {
				if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '-' {
					return "", errors.New("invalid origin DNS name")
				}
			}
		}
	}
	port := u.Port()
	if strings.HasSuffix(u.Host, ":") {
		return "", errors.New("origin port must be between 1 and 65535")
	}
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", errors.New("origin port must be between 1 and 65535")
		}
		if n == 443 {
			port = ""
		} else {
			port = strconv.Itoa(n)
		}
	}
	if port != "" {
		return "https://" + net.JoinHostPort(host, port), nil
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return "https://" + host, nil
}

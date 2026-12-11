package origin

import "testing"

func TestNormalizeBrowserAuthorities(t *testing.T) {
	for value, want := range map[string]string{
		"https://Lemonade.Minerva.home.arpa:9443": "https://lemonade.minerva.home.arpa:9443",
		"https://example.test:443":                "https://example.test",
		"https://example.test:0443":               "https://example.test",
		"https://192.0.2.10:9443":                 "https://192.0.2.10:9443",
		"https://[2001:0db8:0000::1]:9443":        "https://[2001:db8::1]:9443",
		"https://[::1]":                           "https://[::1]",
	} {
		got, err := Normalize(value)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", value, got, err, want)
		}
	}
}

func TestRejectNonExactOrigins(t *testing.T) {
	for _, value := range []string{
		"http://example.test", "https://example.test/", "https://example.test?", "https://example.test#",
		"https://user:secret@example.test", "https://*.example.test", "https://example.test,evil.test",
		"https://example.test\n{ admin :2019 }", "https://example.test:0", "https://example.test:65536",
		"https://127.1", "https://0177.0.0.1", "https://0x7f000001", "https://255.255.255.255",
		"https://example.test:", "https://0.0.0.0:8443", "https://[::]:8443", "https://224.0.0.1",
		"https://[fe80::1%25eth0]:8443", "https://[example.test]:8443", "https://example.test.",
		"https://-example.test", "https://example_.test", "https://éxample.test",
	} {
		if got, err := Normalize(value); err == nil {
			t.Errorf("accepted %q as %q", value, got)
		}
	}
}

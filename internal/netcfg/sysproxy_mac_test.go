package netcfg

import "testing"

// TestRule17MacSystemProxy: on macOS the system proxy is the network's proxy as `scutil
// --proxy` prints it (17 §2.2), read into the Windows shape so pickSystem's rules apply
// unchanged: each enabled scheme (HTTPEnable, HTTPSEnable, SOCKSEnable with its host and
// port), HTTP for other schemes, SOCKS last; ExceptionsList entries (wildcards, macOS's short
// CIDR "169.254/16") and ExcludeSimpleHostnames (names without a dot) go direct. A disabled
// scheme, PAC only, or no proxy at all counts as no system proxy.
func TestRule17MacSystemProxy(t *testing.T) {
	// Captured on macOS 26 with a proxy tool's system-proxy mode on (ClashX-style).
	clash := `<dictionary> {
  ExceptionsList : <array> {
    0 : 127.0.0.1
    1 : localhost
    2 : *.local
    3 : 169.254/16
    4 : 192.168.0.0/16
    5 : timestamp.apple.com
  }
  ExcludeSimpleHostnames : 1
  FTPPassive : 1
  HTTPEnable : 1
  HTTPPort : 7890
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 1
  HTTPSPort : 7892
  HTTPSProxy : 127.0.0.1
  ProxyAutoConfigEnable : 0
  SOCKSEnable : 1
  SOCKSPort : 7891
  SOCKSProxy : 127.0.0.1
}
`
	pick := func(s systemProxySettings, u string) string {
		p, _ := pickSystem(s, mustURL(u))
		if p == nil {
			return "direct"
		}
		return p.String()
	}
	s := macProxy(clash)
	for u, want := range map[string]string{
		"https://github.com/":            "http://127.0.0.1:7892",
		"http://example.com/":            "http://127.0.0.1:7890",
		"ftp://example.com/":             "http://127.0.0.1:7890",
		"http://printer.local/":          "direct",
		"http://169.254.10.1/":           "direct",
		"http://192.168.1.20/":           "direct",
		"http://nas/":                    "direct",
		"https://timestamp.apple.com/":   "direct",
		"https://www.timestamp.apple.co": "http://127.0.0.1:7892",
		"https://10.0.0.1/":              "http://127.0.0.1:7892",
	} {
		if got := pick(s, u); got != want {
			t.Errorf("%s: %s, want %s", u, got, want)
		}
	}

	socksOnly := "<dictionary> {\n  HTTPEnable : 0\n  HTTPPort : 7890\n  HTTPProxy : 127.0.0.1\n  SOCKSEnable : 1\n  SOCKSPort : 1080\n  SOCKSProxy : proxy.lan\n}\n"
	if got := pick(macProxy(socksOnly), "https://github.com/"); got != "socks5://proxy.lan:1080" {
		t.Errorf("SOCKS only: %s", got)
	}

	// Captured on the test Mac with no proxy set: exceptions only.
	none := "<dictionary> {\n  ExceptionsList : <array> {\n    0 : *.local\n    1 : 169.254/16\n  }\n  FTPPassive : 1\n}\n"
	pac := "<dictionary> {\n  ProxyAutoConfigEnable : 1\n  ProxyAutoConfigURLString : http://wpad/proxy.pac\n}\n"
	noPort := "<dictionary> {\n  HTTPEnable : 1\n  HTTPProxy : 127.0.0.1\n}\n"
	for name, dump := range map[string]string{"no proxy": none, "PAC only": pac, "no port": noPort, "scutil failed": ""} {
		if s := macProxy(dump); s.Enabled {
			t.Errorf("%s read as %+v", name, s)
		}
	}

	for in, want := range map[string]string{"169.254/16": "169.254.0.0/16", "10/8": "10.0.0.0/8", "10.1.2.3/32": "10.1.2.3/32", "fe80::/10": "fe80::/10", "*.local": "*.local", "a.b/16": "a.b/16"} {
		if got := macException(in); got != want {
			t.Errorf("macException(%q) = %q, want %q", in, got, want)
		}
	}
}

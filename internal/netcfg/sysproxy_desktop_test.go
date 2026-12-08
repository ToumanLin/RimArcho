package netcfg

import (
	"strings"
	"testing"
)

// TestRule17LinuxDesktopProxy: on Linux the system proxy is the desktop's manual proxy
// (17 §2.2), read into the Windows shape so pickSystem's rules apply unchanged: GNOME's
// gsettings (mode 'manual'; use-same-proxy sends every scheme through the HTTP proxy;
// ignore-hosts with ".domain" suffixes and CIDR ranges) and KDE's kioslaverc (ProxyType=1;
// "host port" or "host:port"; NoProxyFor). PAC/WPAD, KDE's environment mode (the variables
// are read first anyway) and a reversed exception list count as no system proxy.
func TestRule17LinuxDesktopProxy(t *testing.T) {
	gnome := func(mode, same string) string {
		return strings.Join([]string{
			"org.gnome.system.proxy autoconfig-url ''",
			"org.gnome.system.proxy ignore-hosts ['localhost', '127.0.0.0/8', '::1', '.corp.example', '*.lan']",
			"org.gnome.system.proxy mode '" + mode + "'",
			"org.gnome.system.proxy use-same-proxy " + same,
			"org.gnome.system.proxy.http enabled false",
			"org.gnome.system.proxy.http host '127.0.0.1'",
			"org.gnome.system.proxy.http port 7890",
			"org.gnome.system.proxy.https host '127.0.0.1'",
			"org.gnome.system.proxy.https port 7892",
			"org.gnome.system.proxy.socks host '127.0.0.1'",
			"org.gnome.system.proxy.socks port 7891",
			"org.gnome.system.proxy.ftp host ''",
			"org.gnome.system.proxy.ftp port 0",
		}, "\n")
	}
	pick := func(s systemProxySettings, u string) string {
		p, _ := pickSystem(s, mustURL(u))
		if p == nil {
			return "direct"
		}
		return p.String()
	}
	s := gnomeProxy(gnome("manual", "false"))
	for u, want := range map[string]string{
		"https://github.com/":        "http://127.0.0.1:7892",
		"http://example.com/":        "http://127.0.0.1:7890",
		"https://git.corp.example/":  "direct",
		"https://nas.lan/":           "direct",
		"http://127.4.5.6:8080/":     "direct",
		"https://corp.example.org/":  "http://127.0.0.1:7892",
		"https://10.0.0.1/":          "http://127.0.0.1:7892",
		"https://steamcommunity.com": "http://127.0.0.1:7892",
	} {
		if got := pick(s, u); got != want {
			t.Errorf("GNOME %s: %s, want %s", u, got, want)
		}
	}
	if got := pick(gnomeProxy(gnome("manual", "true")), "https://github.com/"); got != "http://127.0.0.1:7890" {
		t.Errorf("use-same-proxy: %s", got)
	}
	socksOnly := "org.gnome.system.proxy mode 'manual'\norg.gnome.system.proxy.socks host 'proxy.local'\norg.gnome.system.proxy.socks port 1080\norg.gnome.system.proxy ignore-hosts @as []"
	if got := pick(gnomeProxy(socksOnly), "https://github.com/"); got != "socks5://proxy.local:1080" {
		t.Errorf("GNOME socks only: %s", got)
	}
	for _, mode := range []string{"none", "auto"} {
		if s := gnomeProxy(gnome(mode, "false")); s.Enabled {
			t.Errorf("GNOME mode %s read as %+v", mode, s)
		}
	}
	if s := gnomeProxy(""); s.Enabled {
		t.Errorf("no gsettings: %+v", s)
	}

	kde := func(typ, extra string) systemProxySettings {
		return kdeProxy(strings.NewReader("[Other]\nProxyType=1\n\n[Proxy Settings]\nProxyType=" + typ + "\nhttpProxy=http://127.0.0.1 7890\nhttpsProxy=http://127.0.0.1:7892/\nsocksProxy=socks://127.0.0.1 7891\nNoProxyFor=localhost,127.0.0.1,.lan,192.168.0.0/16\n" + extra))
	}
	k := kde("1", "")
	for u, want := range map[string]string{
		"https://github.com/":     "http://127.0.0.1:7892",
		"http://example.com/":     "http://127.0.0.1:7890",
		"http://printer.lan/":     "direct",
		"http://192.168.1.20/":    "direct",
		"https://lan.example.com": "http://127.0.0.1:7892",
	} {
		if got := pick(k, u); got != want {
			t.Errorf("KDE %s: %s, want %s", u, got, want)
		}
	}
	if got := pick(kdeProxy(strings.NewReader("[Proxy Settings]\nProxyType=1\nsocksProxy=socks://10.1.1.1 1080\n")), "https://github.com/"); got != "socks5://10.1.1.1:1080" {
		t.Errorf("KDE socks only: %s", got)
	}
	for _, c := range []struct{ typ, extra string }{{"0", ""}, {"2", ""}, {"4", ""}, {"1", "ReversedException=true\n"}} {
		if s := kde(c.typ, c.extra); s.Enabled {
			t.Errorf("KDE ProxyType=%s %q read as %+v", c.typ, c.extra, s)
		}
	}
	if s := kdeProxy(strings.NewReader("[Proxy Settings]\nProxyType=1\nhttpProxy=http://127.0.0.1 0\n")); pick(s, "https://github.com/") != "direct" {
		t.Errorf("KDE without a port: %+v", s)
	}
}

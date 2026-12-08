package netcfg

import (
	"net"
	"strconv"
	"strings"
)

// macProxy reads `scutil --proxy` (macOS: the primary network service's proxies, as System
// Settings › Network › Proxies and tools such as ClashX set them) into the Windows shape
// pickSystem reads (17 §2.2). Each enabled scheme (HTTP, HTTPS, SOCKS) becomes
// "scheme=host:port"; ExceptionsList and ExcludeSimpleHostnames ("<local>") become the
// override list. Automatic configuration (PAC, WPAD) is not read, as on Windows. The parser
// takes text, so tests need no Mac.
func macProxy(dump string) systemProxySettings {
	v := map[string]string{}
	var exceptions []string
	inExceptions := false
	for _, line := range strings.Split(dump, "\n") {
		line = strings.TrimSpace(line)
		k, val, ok := strings.Cut(line, " : ")
		switch {
		case inExceptions && line == "}":
			inExceptions = false
		case inExceptions && ok:
			exceptions = append(exceptions, strings.TrimSpace(val))
		case ok && strings.TrimSpace(k) == "ExceptionsList":
			inExceptions = strings.HasPrefix(strings.TrimSpace(val), "<array>")
		case ok:
			v[strings.TrimSpace(k)] = strings.TrimSpace(val)
		}
	}
	var per []string
	for _, s := range []struct{ key, scheme string }{{"HTTP", "http"}, {"HTTPS", "https"}, {"SOCKS", "socks"}} {
		if v[s.key+"Enable"] != "1" {
			continue
		}
		host := v[s.key+"Proxy"]
		port, _ := strconv.Atoi(v[s.key+"Port"])
		if host == "" || port <= 0 {
			continue
		}
		per = append(per, s.scheme+"="+net.JoinHostPort(host, strconv.Itoa(port)))
	}
	if len(per) == 0 {
		return systemProxySettings{}
	}
	var over []string
	for _, e := range exceptions {
		over = append(over, macException(e))
	}
	if v["ExcludeSimpleHostnames"] == "1" {
		over = append(over, "<local>")
	}
	return systemProxySettings{Enabled: true, Server: strings.Join(per, ";"), Override: overrideList(over)}
}

// macException turns macOS's short CIDR form ("169.254/16", "10/8") into one net.ParseCIDR
// reads ("169.254.0.0/16"); other entries stay as they are.
func macException(e string) string {
	addr, bits, ok := strings.Cut(e, "/")
	if !ok || strings.Contains(addr, ":") {
		return e
	}
	parts := strings.Split(addr, ".")
	if len(parts) >= 4 {
		return e
	}
	for _, p := range parts {
		if _, err := strconv.Atoi(p); err != nil {
			return e
		}
	}
	for len(parts) < 4 {
		parts = append(parts, "0")
	}
	return strings.Join(parts, ".") + "/" + bits
}

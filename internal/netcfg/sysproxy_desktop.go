package netcfg

import (
	"bufio"
	"io"
	"net"
	"strconv"
	"strings"
)

// The Linux desktops' proxy settings, turned into the Windows shape pickSystem reads (17
// §2.2): Server as "http=host:port;https=host:port;socks=host:port", Override as a
// ';'-separated host list. Only manual settings are read; automatic configuration (PAC,
// WPAD) is not, as on Windows. The parsers take text, so tests need no desktop.

// gnomeProxy reads `gsettings list-recursively org.gnome.system.proxy` (GNOME, and the
// desktops that share its settings: Cinnamon, Budgie, Unity, MATE's GSettings).
func gnomeProxy(listing string) systemProxySettings {
	v := map[string]string{}
	for _, line := range strings.Split(listing, "\n") {
		f := strings.SplitN(strings.TrimSpace(line), " ", 3)
		if len(f) == 3 && strings.HasPrefix(f[0], "org.gnome.system.proxy") {
			v[strings.TrimPrefix(f[0], "org.gnome.system.proxy")+" "+f[1]] = strings.TrimSpace(f[2])
		}
	}
	if gvariantString(v[" mode"]) != "manual" {
		return systemProxySettings{}
	}
	hostPort := func(schema string) string {
		h := gvariantString(v[schema+" host"])
		p, _ := strconv.Atoi(strings.TrimPrefix(v[schema+" port"], "uint32 "))
		if h == "" || p <= 0 {
			return ""
		}
		return net.JoinHostPort(h, strconv.Itoa(p))
	}
	s := systemProxySettings{Enabled: true}
	http := hostPort(".http")
	if v[" use-same-proxy"] == "true" && http != "" {
		s.Server = http
	} else {
		var per []string
		for _, scheme := range []string{"http", "https", "socks"} {
			if hp := hostPort("." + scheme); hp != "" {
				per = append(per, scheme+"="+hp)
			}
		}
		s.Server = strings.Join(per, ";")
	}
	s.Override = overrideList(gvariantStrings(v[" ignore-hosts"]))
	return s
}

// gvariantString is a GVariant text string ('manual' or "it's"); "" for anything else.
func gvariantString(s string) string {
	if l := gvariantStrings("[" + s + "]"); len(l) == 1 {
		return l[0]
	}
	return ""
}

// gvariantStrings reads a GVariant string array, ['localhost', '127.0.0.0/8'] or @as [].
func gvariantStrings(s string) []string {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "@as"))
	if !strings.HasPrefix(s, "[") {
		return nil
	}
	var out []string
	for i := 1; i < len(s); i++ {
		q := s[i]
		if q != '\'' && q != '"' {
			continue
		}
		var b strings.Builder
		for i++; i < len(s) && s[i] != q; i++ {
			if s[i] == '\\' && i+1 < len(s) {
				i++
			}
			b.WriteByte(s[i])
		}
		out = append(out, b.String())
	}
	return out
}

// kdeProxy reads KDE's kioslaverc ([Proxy Settings]). ProxyType 1 is manual; 4 (use the
// environment) is already the environment variables, read first. A reversed exception list
// (proxy only the listed hosts) is not supported and counts as no proxy.
func kdeProxy(r io.Reader) systemProxySettings {
	v := map[string]string{}
	section := ""
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			section = line
			continue
		}
		if section != "[Proxy Settings]" {
			continue
		}
		if k, val, ok := strings.Cut(line, "="); ok {
			k = strings.TrimSpace(k)
			if i := strings.Index(k, "["); i > 0 { // localized keys: httpProxy[$e]
				k = k[:i]
			}
			v[k] = strings.TrimSpace(val)
		}
	}
	if v["ProxyType"] != "1" || strings.EqualFold(v["ReversedException"], "true") {
		return systemProxySettings{}
	}
	var per []string
	for _, k := range []struct{ key, scheme string }{{"httpProxy", "http"}, {"httpsProxy", "https"}, {"socksProxy", "socks"}} {
		if hp := kdeHostPort(v[k.key]); hp != "" {
			per = append(per, k.scheme+"="+hp)
		}
	}
	return systemProxySettings{Enabled: true, Server: strings.Join(per, ";"), Override: overrideList(strings.Split(v["NoProxyFor"], ","))}
}

// kdeHostPort turns "http://127.0.0.1 7890" (KDE writes the port after a space) or
// "socks://127.0.0.1:7891" into "127.0.0.1:7890"; "" when there is no host or port.
func kdeHostPort(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	s = strings.TrimRight(s, "/")
	if h, p, ok := strings.Cut(s, " "); ok {
		s = net.JoinHostPort(strings.TrimSpace(h), strings.TrimSpace(p))
	}
	h, p, err := net.SplitHostPort(s)
	if err != nil || h == "" || p == "" || p == "0" {
		return ""
	}
	return s
}

// overrideList joins no-proxy entries for bypassed: ".example.com" (any name under it)
// becomes "*.example.com"; "*" means every host; CIDR ranges stay as they are.
func overrideList(entries []string) string {
	var out []string
	for _, e := range entries {
		e = strings.TrimSpace(e)
		switch {
		case e == "":
		case strings.HasPrefix(e, "."):
			out = append(out, "*"+e)
		default:
			out = append(out, e)
		}
	}
	return strings.Join(out, ";")
}

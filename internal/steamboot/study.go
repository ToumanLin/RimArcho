package steamboot

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Study uses one anonymous CM connection. It never requests a depot key,
// subscribes, or installs. Compare the same small RSC manifest on two
// server classes and a fixed prefix of the same package, never personal items.
// The cm total includes directory, connect and login. A missing server
// class emits nocn or noother (zero duration, false), never a probe failure.
func Study(ctx context.Context, c *http.Client, cdn, notes, reverse bool, record func(string, time.Duration, bool), limit func()) {
	ctx = context.WithValue(ctx, studyLimitKey{}, limit)
	start := time.Now()
	hosts, found := directoryWith(ctx, c)
	record("directory", time.Since(start), found)
	if !found {
		hosts = []string{fallbackCM}
	}
	if ctx.Err() != nil {
		return
	}
	s, e := connectWith(ctx, hosts[0], c, record)
	record("cm", time.Since(start), e == nil)
	if e != nil {
		return
	}
	defer s.c.CloseNow()
	if notes && ctx.Err() == nil {
		start = time.Now()
		b, err := s.call(ctx, 151, "PublishedFile.GetDetails", msg(nil).fixed(1, 2009463077))
		d := b.get(1)
		record("rsc", time.Since(start), err == nil && d.u(1) == 1 && d.u(2) == 2009463077 && d.u(5) == App)
	}
	if !cdn || ctx.Err() != nil {
		return
	}
	start = time.Now()
	src, e := studySource(ctx, s)
	record("catalog", time.Since(start), e == nil)
	if e != nil {
		return
	}
	for _, local := range []bool{reverse, !reverse} {
		if ctx.Err() != nil {
			return
		}
		label, missing := "cdn", "noother"
		if local {
			label, missing = "cncdn", "nocn"
		}
		var host string
		for _, h := range src.hosts {
			if local == localCDN(h) {
				host = h
				break
			}
		}
		if host == "" {
			if local && src.httpOnly&1 != 0 {
				missing = "httpcn"
			}
			if !local && src.httpOnly&2 != 0 {
				missing = "httpother"
			}
			record(missing, 0, false)
			continue
		}
		start = time.Now()
		chunk, reason := manifestProbe(ctx, c, host, src)
		if reason != "" {
			record(label+"."+reason, 0, false)
		}
		record(label, time.Since(start), chunk != "")
		if chunk != "" && ctx.Err() == nil {
			start = time.Now()
			ok := prefixProbe(ctx, c, host, chunk)
			record(label+"64", time.Since(start), ok)
		}
	}
}

func studySource(ctx context.Context, s *cm) (source, error) {
	b, e := s.call(ctx, 151, "PublishedFile.GetDetails", msg(nil).fixed(1, BetaRSC))
	d := b.get(1)
	if e != nil || d.u(1) != 1 || d.u(2) != BetaRSC || d.u(5) != App || d.u(14) == 0 {
		return source{}, errInvalid
	}
	return servers(ctx, s, source{gid: d.u(14)})
}

// Only a fixed reason leaves this layer. Never retain the URL, chain or error string.
func certificateClass(err error) string {
	var cert *tls.CertificateVerificationError
	if !errors.As(err, &cert) {
		return ""
	}
	var mismatch x509.HostnameError
	var unknown x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	switch {
	case errors.As(err, &mismatch):
		return "name"
	case errors.As(err, &unknown):
		return "issuer"
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return "time"
	}
	return "cert"
}

func manifestProbe(ctx context.Context, c *http.Client, host string, src source) (string, string) {
	ctx, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	url := fmt.Sprintf("https://%s/depot/294100/manifest/%d/5/%d", host, src.gid, src.code)
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return "", ""
	}
	res, e := c.Do(req)
	if e != nil {
		return "", certificateClass(e)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", ""
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 128<<10))
	if e != nil {
		return "", ""
	}
	list, e := chunks(b)
	if e != nil {
		return "", ""
	}
	for _, part := range list {
		if part.u(5) >= 65536 {
			return fmt.Sprintf("%x", part.get(1)), ""
		}
	}
	return "", ""
}

func prefixProbe(ctx context.Context, c *http.Client, host, chunk string) bool {
	ctx, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	req, e := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/depot/294100/chunk/"+chunk, nil)
	if e != nil {
		return false
	}
	req.Header.Set("Range", "bytes=0-65535")
	res, e := c.Do(req)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != 206 && res.StatusCode != 200 {
		return false
	}
	if res.StatusCode == 206 && !strings.HasPrefix(res.Header.Get("Content-Range"), "bytes 0-65535/") {
		return false
	}
	if strings.Contains(strings.ToLower(res.Header.Get("Content-Type")), "html") {
		return false
	}
	_, e = io.CopyN(io.Discard, res.Body, 65536)
	return e == nil
}

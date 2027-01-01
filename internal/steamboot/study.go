package steamboot

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Study uses one anonymous CM connection. It never requests a depot key,
// subscribes, or installs. Compare the same small RSC manifest on two
// server classes and a fixed prefix of the same package, never personal items.
func Study(ctx context.Context, c *http.Client, cdn, notes, reverse bool, record func(string, time.Duration, bool), limit func()) {
	ctx = context.WithValue(ctx, studyLimitKey{}, limit)
	start := time.Now()
	hosts := directoryWith(ctx, c)
	if len(hosts) == 0 {
		record("cm", time.Since(start), false)
		return
	}
	if ctx.Err() != nil {
		return
	}
	s, e := connectWith(ctx, hosts[0], c)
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
		for _, host := range src.hosts {
			if local != localCDN(host) || ctx.Err() != nil {
				continue
			}
			label := "cdn"
			if local {
				label = "cncdn"
			}
			start = time.Now()
			chunk := manifestProbe(ctx, c, host, src)
			record(label, time.Since(start), chunk != "")
			if chunk != "" && ctx.Err() == nil {
				start = time.Now()
				ok := prefixProbe(ctx, c, host, chunk)
				record(label+"64", time.Since(start), ok)
			}
			break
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

func manifestProbe(ctx context.Context, c *http.Client, host string, src source) string {
	ctx, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	url := fmt.Sprintf("https://%s/depot/294100/manifest/%d/5/%d", host, src.gid, src.code)
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return ""
	}
	res, e := c.Do(req)
	if e != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return ""
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 128<<10))
	if e != nil {
		return ""
	}
	list, e := chunks(b)
	if e != nil {
		return ""
	}
	for _, part := range list {
		if part.u(5) >= 65536 {
			return fmt.Sprintf("%x", part.get(1))
		}
	}
	return ""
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

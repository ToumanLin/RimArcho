package netcfg

import (
	"context"
	"net/http"
	"net/http/httptrace"
	"strings"
	"time"
)

// GitGudReachability sends one anonymous HEAD. A redirect is an answer,
// not proof that an archive can be fetched. Never follow it or retry.
func GitGudReachability(parent context.Context) (Performance, bool) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	ctx, free, err := BeginTransfer(WithPriority(ctx, PriorityResearch), false)
	if err != nil {
		return Performance{}, false
	}
	defer free()
	req, _ := http.NewRequestWithContext(ctx, http.MethodHead, "https://gitgud.io/", nil)
	if p, e := ProxyFor(req); e != nil || p != nil || ctx.Err() != nil {
		return Performance{}, false
	}
	tr := &http.Transport{DisableKeepAlives: true, ForceAttemptHTTP2: true, MaxResponseHeaderBytes: 64 << 10}
	defer tr.CloseIdleConnections()
	p := gitGudHead(req, tr)
	return p, parent.Err() == nil
}

func gitGudHead(req *http.Request, tr http.RoundTripper) Performance {
	o := observe("gitgud", "reachability", "network")
	req.Header.Set("User-Agent", "RimArcho Transport Research")
	resp, e := tr.RoundTrip(req.WithContext(httptrace.WithClientTrace(req.Context(), o.trace())))
	if e != nil {
		return o.finish("")
	}
	resp.Body.Close()
	result := "http"
	switch {
	case strings.EqualFold(resp.Header.Get("cf-mitigated"), "challenge"):
		result = "challenge"
	case resp.StatusCode == 403:
		result = "forbidden"
	case resp.StatusCode == 429:
		result = "limited"
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		result = "ok"
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		result = "redirect"
	}
	p := o.finish(result)
	if resp.ProtoMajor == 2 {
		p.HTTP = "h2"
	} else if resp.ProtoMajor == 1 {
		p.HTTP = "h1"
	}
	return p
}

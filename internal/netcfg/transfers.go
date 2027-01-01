package netcfg

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Performance is an anonymous observation of one player operation. No arbitrary
// strings, URLs, peer addresses, exact times or identifiers cross this boundary.
type Performance struct {
	Steps      string `json:"steps,omitempty"`
	Blocks     string `json:"cdn_blocks,omitempty"`
	ReadPolicy string `json:"read_policy,omitempty"`
	ReadStats  string `json:"read_stats,omitempty"`
	Action     string `json:"action,omitempty"`
	Build      string `json:"build,omitempty"`
	Role       string `json:"role,omitempty"`
	Connection string `json:"connection,omitempty"`
	Delivery   string `json:"delivery,omitempty"`
	Elapsed    string `json:"elapsed,omitempty"`

	LanguageGroup string `json:"lang_group,omitempty"`
	SteamKind     string `json:"steam_kind,omitempty"`
	Metadata      string `json:"metadata,omitempty"`
	Verify        string `json:"verify,omitempty"`
	Stalls        string `json:"stalls,omitempty"`
	Login         string `json:"login,omitempty"`
	Manifest      string `json:"manifest,omitempty"`
	Switches      string `json:"switches,omitempty"`
	Chunks        string `json:"chunks,omitempty"`
	Repeated      string `json:"repeated,omitempty"`
	Source        string `json:"source"`
	Operation     string `json:"operation"`
	Cache         string `json:"cache"`
	Result        string `json:"result"`
	DNS           string `json:"dns"`
	Connect       string `json:"connect"`
	TLS           string `json:"tls"`
	First         string `json:"first"`
	Total         string `json:"total"`
	Gap           string `json:"gap"`
	Size          string `json:"size"`
	Rate          string `json:"rate"`
	Retries       string `json:"retries"`
	HTTP          string `json:"http"`
	Family        string `json:"family"`
}

func SourceClass(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return ""
	}
	switch strings.ToLower(u.Hostname()) {
	case "github.com", "api.github.com", "raw.githubusercontent.com", "codeload.github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com":
		return "github"
	case "gitgud.io":
		return "gitgud"
	case "gitlab.com":
		return "gitlab"
	case "www.loverslab.com", "loverslab.com":
		return "loverslab"
	case "steamcommunity.com", "api.steampowered.com", "community.steamstatic.com", "images.steamusercontent.com":
		return "steam"
	}
	return ""
}

func StepDuration(d time.Duration) string { return durationClass(d) }

func durationClass(d time.Duration) string {
	switch {
	case d < 0:
		return "na"
	case d < 250*time.Millisecond:
		return "lt250ms"
	case d < time.Second:
		return "lt1s"
	case d < 3*time.Second:
		return "lt3s"
	case d < 10*time.Second:
		return "lt10s"
	case d < time.Minute:
		return "lt60s"
	default:
		return "gte60s"
	}
}
func byteClass(n int64) string {
	switch {
	case n < 0:
		return "na"
	case n == 0:
		return "zero"
	case n < 64<<10:
		return "lt64k"
	case n < 1<<20:
		return "lt1m"
	case n < 16<<20:
		return "lt16m"
	case n < 256<<20:
		return "lt256m"
	default:
		return "gte256m"
	}
}

// An observation is private to one logical request, including bounded retries.
// Trace hooks can arrive concurrently, including after a failed dial.
type observation struct {
	mu                          sync.Mutex
	start, dns, dial, tls, last time.Time
	gap                         time.Duration
	bytes                       int64
	stage                       string
	record                      Performance
}

func observe(source, op, cache string) *observation {
	return &observation{start: time.Now(), stage: "error", record: Performance{Source: source, Operation: op, Cache: cache, DNS: "na", Connect: "na", TLS: "na", First: "na", Gap: "na", Size: "na", Rate: "na", Retries: "0", HTTP: "na", Family: "na"}}
}
func (o *observation) trace() *httptrace.ClientTrace {
	begin := func(t *time.Time, stage string) { o.mu.Lock(); defer o.mu.Unlock(); *t = time.Now(); o.stage = stage }
	end := func(t *time.Time, v *string) {
		o.mu.Lock()
		defer o.mu.Unlock()
		if !t.IsZero() {
			*v = durationClass(time.Since(*t))
		}
	}
	return &httptrace.ClientTrace{
		DNSStart:          func(httptrace.DNSStartInfo) { begin(&o.dns, "dns") },
		DNSDone:           func(httptrace.DNSDoneInfo) { end(&o.dns, &o.record.DNS) },
		ConnectStart:      func(string, string) { begin(&o.dial, "connect") },
		ConnectDone:       func(string, string, error) { end(&o.dial, &o.record.Connect) },
		TLSHandshakeStart: func() { begin(&o.tls, "tls") },
		TLSHandshakeDone:  func(tls.ConnectionState, error) { end(&o.tls, &o.record.TLS) },
		GotConn: func(i httptrace.GotConnInfo) {
			o.mu.Lock()
			defer o.mu.Unlock()
			o.stage = "headers"
			o.record.Connection = "fresh"
			if i.Reused {
				o.record.Connection = "reused"
			}
			if a, ok := i.Conn.RemoteAddr().(*net.TCPAddr); ok {
				o.record.Family = "v6"
				if a.IP.To4() != nil {
					o.record.Family = "v4"
				}
			}
		},
		GotFirstResponseByte: func() { o.mu.Lock(); defer o.mu.Unlock(); o.record.First = durationClass(time.Since(o.start)) },
	}
}
func (o *observation) read(n int) {
	if n <= 0 {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	if !o.last.IsZero() {
		o.gap = max(o.gap, now.Sub(o.last))
	}
	o.last = now
	o.bytes += int64(n)
}
func (o *observation) finish(result string) Performance {
	o.mu.Lock()
	defer o.mu.Unlock()
	p := o.record
	if result == "" {
		result = o.stage
	}
	p.Result = result
	d := time.Since(o.start)
	p.Total = durationClass(d)
	if !o.last.IsZero() {
		p.Gap = durationClass(max(o.gap, time.Since(o.last)))
		p.Size = byteClass(o.bytes)
		if d > 0 {
			p.Rate = byteClass(int64(float64(o.bytes) / d.Seconds()))
		}
	}
	return p
}

// Work runs operations without HTTP trace hooks (e.g. go-git); never infer
// protocol or failure phase for traffic owned by a different client.
func Work(raw, op, cache string, emit func(Performance)) func(error) {
	src := SourceClass(raw)
	if src == "" || emit == nil {
		return func(error) {}
	}
	o := observe(src, op, cache)
	if cache == "network" {
		o.record.Retries = "na"
	}
	return func(err error) {
		result := "ok"
		if err != nil {
			result = "error"
		}
		if errors.Is(err, context.Canceled) {
			result = "canceled"
		}
		emit(o.finish(result))
	}
}

// TransferTransport wraps the caller's existing transport, including its proxy,
// cookie and redirect policy. Slots are held through body close, not just headers.
type TransferTransport struct {
	Base      http.RoundTripper
	Operation string
	Emit      func(Performance)
	Progress  func(int64, int64)
}
type transferKey struct{}
type progressKey struct{}
type retryKey struct{}
type routeObserverKey struct{}

// WithRetries counts resumption attempts without retaining the resource URL.
func WithRetries(ctx context.Context, n int) context.Context {
	return context.WithValue(ctx, retryKey{}, n)
}

func (o *observation) retry() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.record.Retries == "0" {
		o.record.Retries = "1"
	} else {
		o.record.Retries = "2+"
	}
}

func WithProgress(ctx context.Context, report func(int64, int64)) context.Context {
	return context.WithValue(ctx, progressKey{}, report)
}

func WithOperation(ctx context.Context, op string) context.Context {
	return context.WithValue(ctx, transferKey{}, op)
}

func (t TransferTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	op := t.Operation
	if v, ok := req.Context().Value(transferKey{}).(string); ok {
		op = v
	}
	limit := metadataTimeout
	file := op == "file" || op == "archive"
	if file {
		limit = fileTimeout
		if report, ok := req.Context().Value(progressKey{}).(func(int64, int64)); ok {
			t.Progress = report
		}
	}
	ctx, cancel := context.WithTimeout(req.Context(), limit)
	ctx, free, err := BeginTransfer(ctx, file)
	if err != nil {
		cancel()
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, err
	}
	release := func() { free(); cancel() }
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	source := SourceClass(req.URL.String())
	if op == "" {
		source = ""
	}
	o := observe(source, op, "network")
	if source == "steam" && op == "page" {
		o.record.Role = steamRole(req.URL)
	}
	if n, _ := ctx.Value(retryKey{}).(int); n > 0 {
		o.retry()
		if n > 1 {
			o.retry()
		}
	}
	emit := func(result string) {
		release()
		if source != "" && t.Emit != nil {
			t.Emit(o.finish(result))
		}
	}
	if source != "" && t.Emit != nil {
		ctx = httptrace.WithClientTrace(context.WithValue(ctx, routeObserverKey{}, o), o.trace())
	}
	// Do not replay file actions, form posts, session requests or rate limits.
	retry := source != "" && req.URL.RawQuery == "" && op == "readme" && req.Method == "GET" && req.Body == nil && req.Header.Get("Cookie") == "" && req.Header.Get("Authorization") == ""
	if op == "image" || op == "readme" || op == "archive" {
		base = AssetTransport{Base: base, retry: o.retry, Readme: op == "readme"}
	}
	for attempt := 0; ; attempt++ {
		res, err := base.RoundTrip(req.Clone(ctx))
		if err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				emit("canceled")
			} else {
				emit("")
			}
			return nil, err
		}
		if retry && attempt == 0 && (res.StatusCode == 502 || res.StatusCode == 504) && res.Header.Get("Retry-After") == "" {
			res.Body.Close()
			o.retry()
			select {
			case <-ctx.Done():
				emit("canceled")
				return nil, ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
			continue
		}
		o.mu.Lock()
		switch res.ProtoMajor {
		case 1:
			o.record.HTTP = "h1"
		case 2:
			o.record.HTTP = "h2"
		case 3:
			o.record.HTTP = "h3"
		}
		if res.StatusCode == 304 {
			o.record.Cache = "validated"
		}
		o.last = time.Now()
		o.mu.Unlock()
		result := transferResult(req, res, source, op)
		res.Body = &transferBody{ReadCloser: res.Body, o: o, done: emit, ctx: ctx, result: result, progress: t.Progress, total: res.ContentLength}
		return res, nil
	}
}

type transferBody struct {
	io.ReadCloser
	o          *observation
	done       func(string)
	once       sync.Once
	ctx        context.Context
	result     string
	progress   func(int64, int64)
	mu         sync.Mutex
	total, got int64
}

// TransferOutcome refines a network observation before Close. Only known outcomes
// can cross this boundary; an application error cannot mask transport failure.
func TransferOutcome(res *http.Response, outcome string) {
	b, ok := res.Body.(*transferBody)
	if !ok {
		return
	}
	switch outcome {
	case "challenge", "auth", "invalid", "resumed", "restarted":
	default:
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.result == "ok" || (b.result == "http" && (outcome == "challenge" || outcome == "auth")) {
		b.result = outcome
	}
}

func (b *transferBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.o.read(n)
	b.mu.Lock()
	b.got += int64(n)
	got := b.got
	if err != nil && err != io.EOF {
		b.result = "body"
	}
	b.mu.Unlock()
	if b.progress != nil && n > 0 {
		b.progress(got, b.total)
	}
	return n, err
}
func (b *transferBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if errors.Is(b.ctx.Err(), context.Canceled) {
			b.result = "canceled"
		} else if b.result == "ok" && (err != nil || b.total > 0 && b.got < b.total) {
			b.result = "body"
		}
		b.done(b.result)
	})
	return err
}

// BrowserFile measures only the transfer, excluding time spent interacting with the page.
type BrowserFile struct {
	o    *observation
	last int64
}

func NewBrowserFile() *BrowserFile { return &BrowserFile{} }
func (b *BrowserFile) Bytes(n int64) {
	if b.o == nil {
		b.o = observe("loverslab", "browser-file", "network")
	}
	if n > b.last {
		b.o.read(int(n - b.last))
		b.last = n
	}
}
func (b *BrowserFile) End(result string) (Performance, bool) {
	if b.o == nil {
		if result != "external" {
			return Performance{}, false
		}
		b.o = observe("loverslab", "browser-file", "network")
	}
	return b.o.finish(result), true
}

func transferResult(req *http.Request, res *http.Response, source, op string) string {
	result := "ok"
	if strings.EqualFold(res.Header.Get("cf-mitigated"), "challenge") {
		result = "challenge"
	} else if res.StatusCode == http.StatusUnauthorized {
		result = "auth"
	} else if res.StatusCode >= 400 {
		result = "http"
	} else if res.StatusCode >= 300 && res.StatusCode != 304 {
		result = "redirect"
		if source == "loverslab" && op == "file" && (res.StatusCode == 301 || res.StatusCode == 302 || res.StatusCode == 303 || res.StatusCode == 307 || res.StatusCode == 308) {
			if dst, err := req.URL.Parse(res.Header.Get("Location")); err == nil && dst.Scheme == "https" && dst.Hostname() != "" && dst.User == nil && dst.Port() == "" && SourceClass(dst.String()) != "loverslab" {
				result = "external"
			}
		}
	}
	return result
}
func (t TransferTransport) FinishBrowserFile(b *BrowserFile, result string) {
	if t.Emit != nil {
		if p, ok := b.End(result); ok {
			t.Emit(p)
		}
	}
}

package netstudy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/releasefeed"
	"github.com/ToumanLin/RimArcho/internal/steamboot"
)

const origin = "https://feedback.zixianz.com/transport-research/active/v1"
const digest = "48fae4759e72548df075dff255c16676c08c54dea72fda0417220cb369434c2a"
const raw = "https://raw.githubusercontent.com/ToumanLin/RimArcho/a8114a612f270d17a2f17832f3c966270c65660b/README.md"
const asset = "https://github.com/ToumanLin/RimArcho/releases/download/v1.3.4-network.3/archo-1.3.4-network.3-windows-amd64.zip.sha256"
const page = "https://steamcommunity.com/sharedfiles/filedetails/?id=2009463077"

type Report struct {
	Certificates map[string]string `json:"certificates,omitempty"`
	Selected     uint8             `json:"selected"` // CM, CDN, Release, Raw, Workshop, Beijing (low bit first)
	HTTPOnly     uint8             `json:"httpOnly,omitempty"`
	Absent       uint8             `json:"absent"`   // explicit server-list absence: mainland=1, other=2
	Deadline     bool              `json:"deadline"` // overall probe or Steam sub-budget expired
	Plan         int64             `json:"plan"`
	Language     string            `json:"language"`
	Build        string            `json:"build"`
	Legs         map[string]string `json:"legs"`
}
type Run struct {
	Report        Report
	Bytes         int64
	Elapsed       time.Duration
	Limited, Sent bool
}
type round struct {
	c *http.Client
	r *Report
}

func read(ctx context.Context, c *http.Client, url string, limit int64) ([]byte, bool) {
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return nil, false
	}
	res, e := c.Do(req)
	if e != nil {
		return nil, false
	}
	defer res.Body.Close()
	if url == asset && res.StatusCode == 302 {
		u, e := res.Location()
		if e != nil || u.Scheme != "https" || u.Host != "release-assets.githubusercontent.com" || u.User != nil {
			return nil, false
		}
		return read(ctx, c, u.String(), limit)
	}
	if res.StatusCode != 200 || res.ContentLength > limit {
		return nil, false
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	return b, e == nil && len(b) > 0 && int64(len(b)) <= limit
}
func (q round) record(name string, d time.Duration, ok bool) {
	if arm, reason, ok := strings.Cut(name, "."); ok {
		if q.r.Certificates == nil {
			q.r.Certificates = make(map[string]string)
		}
		q.r.Certificates[arm] = reason
		return
	}
	switch name {
	case "httpcn":
		q.r.HTTPOnly |= 1
		return
	case "httpother":
		q.r.HTTPOnly |= 2
		return
	case "nocn":
		q.r.Absent |= 1
		return
	case "noother":
		q.r.Absent |= 2
		return
	}
	state := "fail/"
	if ok {
		state = "ok/"
	}
	q.r.Legs[name] = state + netcfg.StepDuration(d)
}
func (q round) check(ctx context.Context, name string) {
	if ctx.Err() != nil {
		return
	}
	start := time.Now()
	ok := false
	defer func() { q.record(name, time.Since(start), ok) }()
	switch name {
	case "raw":
		b, yes := read(ctx, q.c, raw, 64<<10)
		ok = yes && fmt.Sprintf("%x", sha256.Sum256(b)) == "73e7cce21b6d027dd042c89447bbd2a323d09a381a2acd63045e4729402bb10d"
	case "release":
		b, yes := read(ctx, q.c, asset, 1024)
		fields := strings.Fields(string(b))
		ok = yes && len(fields) > 0 && fields[0] == digest
	case "signed":
		key, _ := hex.DecodeString(releasefeed.PublicKey)
		_, e := releasefeed.ReadFor(ctx, releasefeed.PreviewOrigin+"/network.json", key, q.c.Transport, releasefeed.Preview)
		ok = e == nil
	case "bj":
		b, yes := read(ctx, q.c, "https://cn.airelaypro.com/health", 4096)
		var h struct{ OK bool }
		ok = yes && json.Unmarshal(b, &h) == nil && h.OK
	case "web":
		b, yes := read(ctx, q.c, page, 512<<10)
		ok = yes && bytes.Contains(b, []byte("workshopItemTitle")) && bytes.Contains(b, []byte("2009463077"))
	}
}

func (q round) execute(ctx context.Context, set [6]bool) {
	for i, chosen := range set {
		if chosen {
			q.r.Selected |= 1 << i
		}
	}
	reverse := rand.IntN(2) == 0
	if set[4] && reverse {
		q.check(ctx, "web")
	}
	if (set[0] || set[1] || set[4]) && ctx.Err() == nil {
		work, stop := context.WithTimeout(ctx, 13*time.Second)
		steamboot.Study(work, q.c, set[1], set[4], reverse, q.record, q.c.Transport.(guarded).b.limit)
		q.r.Deadline = work.Err() == context.DeadlineExceeded
		stop()
	}
	if set[4] && !reverse {
		q.check(ctx, "web")
	}
	if set[2] {
		a, b := "release", "signed"
		if reverse {
			a, b = b, a
		}
		q.check(ctx, a)
		q.check(ctx, b)
	}
	if set[3] {
		q.check(ctx, "raw")
	}
	if set[5] {
		q.check(ctx, "bj")
	}
}

// Trial uses the real network but never requests a plan or submits a report.
func Trial(ctx context.Context, p Plan) Run { return run(ctx, p, "", "", nil) }

var betaVersion = regexp.MustCompile(`^[0-9]{1,3}[.][0-9]{1,3}[.][0-9]{1,3}-network[.][1-9][0-9]{0,3}$`)

func Sample(ctx context.Context, build, language string, allowed func() bool) Run {
	if !betaVersion.MatchString(build) || (language != "zh-Hans" && language != "other") || allowed == nil || !allowed() {
		return Run{}
	}
	return run(ctx, Default(), build, language, allowed)
}
func run(parent context.Context, p Plan, build, language string, allowed func() bool) (out Run) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	b := &budget{stop: cancel}
	b.left.Store(MaxBytes)
	c := b.client()
	defer c.CloseIdleConnections()
	defer func() {
		out.Bytes = MaxBytes - b.left.Load()
		out.Elapsed = time.Since(start)
		out.Limited = b.limited.Load()
	}()
	probes, end := context.WithTimeout(ctx, 25*time.Second)
	defer end()
	if allowed != nil {
		data, ok := read(probes, c, origin+"/plan", 2048)
		if !ok || !allowed() {
			return
		}
		if string(data) != "{}" {
			signed, e := Verify(data, time.Now())
			if e != nil {
				return
			}
			p = signed
		}
	}
	out.Report = Report{Plan: p.Revision, Language: language, Build: build, Legs: map[string]string{}}
	q := round{c, &out.Report}
	q.execute(probes, p.pick(rand.IntN))
	out.Report.Deadline = out.Report.Deadline || probes.Err() == context.DeadlineExceeded
	end()
	if allowed != nil && ctx.Err() == nil && len(out.Report.Legs) > 0 && allowed() {
		data, _ := json.Marshal(out.Report)
		req, _ := http.NewRequestWithContext(ctx, "POST", origin, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if res, e := c.Do(req); e == nil {
			res.Body.Close()
			out.Sent = res.StatusCode == 204
		}
	}
	return
}

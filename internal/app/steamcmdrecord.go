package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
)

// A SteamCMD download record (17 §2.2 "SteamCMD downloads", GitHub #75): for each SteamCMD run
// of Workshop downloads, how long each step took, how bytes arrived, how it ended and which
// content servers its logs named. It always goes to RimArcho's log; with network research on,
// it also goes, in bands, to Transport research's collector. It serves to measure whether
// and where SteamCMD's downloads stall for mainland players.

// steamCMDRecordsADay is the most records one install sends a UTC day.
const steamCMDRecordsADay = 6

const steamCMDRecordKey = "network:steamcmd-research"

var (
	// a host name in a line of content_log.txt; only Steam content servers are kept (SteamCMDHost)
	steamCMDHostRe = regexp.MustCompile(`(?i)\b[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+\.[a-z]{2,}\b`)
	steamCMDCellRe = regexp.MustCompile(`(?i)\bCell\s*ID\s*[:=]?\s*(\d{1,4})\b`)
	// a content server's failure in content_log.txt: HTTP errors, timeouts, refused connections
	steamCMDCDNFail = regexp.MustCompile(`(?i)(received\s+(?:[45]\d\d|0)\b|http\s+error|timed?\s*out|timeout|connection\s+(?:refused|reset|failed|closed)|failed\s+to\s+(?:connect|download|send)|no\s+connection|unreachable)`)
	steamCMDTimeout = regexp.MustCompile(`(?i)timeout downloading (?:workshop )?item`)
)

// steamCMDRecorder follows one SteamCMD run: runWorkshopSteamCMD tells it each log line
// (line) and, every poll, the step and the bytes written (observe).
type steamCMDRecorder struct {
	login   string
	attempt int
	items   int

	began    bool
	last     time.Time
	step     string
	phases   map[string]time.Duration
	counter  bool  // the system counts SteamCMD's written bytes
	written  int64 // the last reading
	dlStart  time.Time
	first    time.Duration // to the first byte after the download step began; -1 none yet
	lastByte time.Time
	gap      time.Duration
	dlBytes  int64
	size     int64
	hosts    map[string]int // Steam content servers the logs named, by how often
	cdnFails int
	timeout  bool
	cell     string // Steam's cell ID, kept in the log only
}

func newSteamCMDRecorder(account string, attempt, items int) *steamCMDRecorder {
	login := "account"
	if account == "" || strings.EqualFold(account, "anonymous") {
		login = "anonymous"
	}
	return &steamCMDRecorder{login: login, attempt: attempt, items: items, phases: map[string]time.Duration{},
		first: -1, hosts: map[string]int{}}
}

// begin is when SteamCMD starts (after waiting for another SteamCMD run, which is not counted).
func (r *steamCMDRecorder) begin(now time.Time) {
	if r == nil || r.began {
		return
	}
	r.began, r.last, r.step = true, now, SteamCMDStart
}

// line notes a line of any of SteamCMD's logs.
func (r *steamCMDRecorder) line(text string) {
	if r == nil {
		return
	}
	if steamCMDTimeout.MatchString(text) {
		r.timeout = true
	}
	r.size += steamCMDStage(text)
	low := strings.ToLower(text)
	if m := steamCMDCellRe.FindStringSubmatch(text); m != nil {
		r.cell = m[1]
	}
	named := false
	for _, h := range steamCMDHostRe.FindAllString(low, -1) {
		if _, _, ok := feedback.SteamCMDHost(h); ok {
			r.hosts[h]++
			named = true
		}
	}
	// a failure counts only on a line about a content server, not SteamCMD's own update
	if named && steamCMDCDNFail.MatchString(low) {
		r.cdnFails++
	}
}

// observe takes the step SteamCMD is in now and a reading of the bytes it has written (ok
// false where the system gives none). The time since the last observation counts for the step
// before; bytes count while the step was download.
func (r *steamCMDRecorder) observe(now time.Time, step string, written int64, ok bool) {
	if r == nil {
		return
	}
	r.begin(now)
	if now.After(r.last) {
		r.phases[r.step] += now.Sub(r.last)
	}
	downloading := r.step == SteamCMDDownload
	if ok {
		if r.counter && downloading && written > r.written {
			r.dlBytes += written - r.written
			if r.first < 0 {
				r.first = now.Sub(r.dlStart)
			}
			r.gap = max(r.gap, now.Sub(r.lastByte))
			r.lastByte = now
		}
		r.counter, r.written = true, max(written, r.written)
	}
	if downloading {
		r.gap = max(r.gap, now.Sub(r.lastByte))
	}
	if step != "" && step != r.step {
		if step == SteamCMDDownload {
			if r.dlStart.IsZero() {
				r.dlStart = now
			}
			r.lastByte = now // time in other steps is no gap
		}
		r.step = step
	}
	r.last = now
}

// steamCMDEnd is how a run ended, from its items' outcomes.
func steamCMDEnd(ctx context.Context, timeout bool, ids []string, parsed map[string]workshopOutcome) string {
	if ctx.Err() != nil {
		return "canceled"
	}
	if timeout {
		return "timeout"
	}
	confirmed, kind := 0, ""
	for _, id := range ids {
		if parsed[id].confirmed {
			confirmed++
		} else if kind == "" {
			kind = parsed[id].kind
			if kind == "" {
				kind = "crash"
			}
		}
	}
	switch {
	case confirmed == len(ids):
		return "ok"
	case confirmed > 0:
		return "partial"
	}
	switch kind {
	case "network", "disk", "missing", "crash":
		return kind
	case "login", "anonymous-login", "password", "password-untyped", "guard":
		return "login"
	case "permission", "account":
		return "denied"
	}
	return "other"
}

// record is the run's record, now that it ended.
func (r *steamCMDRecorder) record(now time.Time, end string) feedback.SteamCMDRecord {
	if r.began {
		r.observe(now, "", r.written, false)
	}
	band := feedback.SteamCMDPhaseBand
	rec := feedback.SteamCMDRecord{Version: 1, Login: r.login, Attempt: min(max(r.attempt, 1), 3),
		Items: feedback.SteamCMDItemsBand(r.items), Size: feedback.SteamCMDSizeBand(r.size), End: end,
		Start: band(r.phases[SteamCMDStart]), Update: band(r.phases[SteamCMDUpdate]),
		SignIn: band(r.phases[SteamCMDLogin]), Prepare: band(r.phases[SteamCMDPrepare]),
		Download: band(r.phases[SteamCMDDownload]), Verify: band(r.phases[SteamCMDVerify]),
		Commit: band(r.phases[SteamCMDCommit]), FirstByte: "none", Gap: "none", Rate: "none",
		CDN: "none", CDNErrors: feedback.SteamCMDCountBand(r.cdnFails)}
	if dl := r.phases[SteamCMDDownload]; r.counter && !r.dlStart.IsZero() {
		rec.FirstByte, rec.Gap = "never", band(r.gap)
		if r.first >= 0 {
			rec.FirstByte = band(max(r.first, time.Millisecond))
		}
		rec.Rate = "zero"
		if dl > 0 && r.dlBytes > 0 {
			rec.Rate = feedback.SteamCMDRateBand(float64(r.dlBytes) / dl.Seconds())
		}
	}
	if host := r.mainHost(); host != "" {
		rec.CDN, rec.Pop, _ = feedback.SteamCMDHost(host)
		if rec.CDN != "valve" {
			rec.Pop = ""
		}
	}
	return rec
}

// mainHost is the content server the logs named most (the first by name on a tie).
func (r *steamCMDRecorder) mainHost() string {
	best, n := "", 0
	for h, c := range r.hosts {
		if c > n || c == n && h < best {
			best, n = h, c
		}
	}
	return best
}

// logLine is the record as RimArcho's log shows it: the bands, and the content servers by name
// with how often each was named (never an address), and Steam's cell ID.
func (r *steamCMDRecorder) logLine(rec feedback.SteamCMDRecord) string {
	hosts := make([]string, 0, len(r.hosts))
	for h, n := range r.hosts {
		hosts = append(hosts, fmt.Sprintf("%s×%d", h, n))
	}
	sort.Strings(hosts)
	ms := func(step string) int64 { return r.phases[step].Milliseconds() }
	first := "none"
	if r.first >= 0 {
		first = fmt.Sprintf("%dms", r.first.Milliseconds())
	} else if r.counter && !r.dlStart.IsZero() {
		first = "never"
	}
	return fmt.Sprintf("steamcmd run: end=%s login=%s attempt=%d items=%d size=%d steps(ms) start=%d update=%d sign_in=%d prepare=%d download=%d verify=%d commit=%d first_byte=%s longest_gap=%dms bytes=%d counted=%t rate=%s cdn_errors=%d cell=%s hosts=[%s]",
		rec.End, rec.Login, rec.Attempt, r.items, r.size, ms(SteamCMDStart), ms(SteamCMDUpdate), ms(SteamCMDLogin),
		ms(SteamCMDPrepare), ms(SteamCMDDownload), ms(SteamCMDVerify), ms(SteamCMDCommit), first,
		r.gap.Milliseconds(), r.dlBytes, r.counter, rec.Rate, r.cdnFails, r.cell, strings.Join(hosts, " "))
}

type steamCMDRecordDay struct {
	Day string
	N   int
}

// reportSteamCMDRun logs the run's record and, with network research on (the same consent and
// collector as the transport studies, 17 §2.2), sends it: at most steamCMDRecordsADay a UTC
// day, once, in the background; never queued or written to disk.
func (a *App) reportSteamCMDRun(r *steamCMDRecorder, rec feedback.SteamCMDRecord) {
	if r == nil || !r.began {
		return
	}
	log.Print(r.logLine(rec))
	if a.Store == nil || !a.researchEnabled() {
		return
	}
	day := a.Now().UTC().Format(time.DateOnly)
	allowed := false
	if err := a.Store.UpdateMeta(steamCMDRecordKey, func(old string) (string, error) {
		var d steamCMDRecordDay
		_ = json.Unmarshal([]byte(old), &d)
		if d.Day != day {
			d = steamCMDRecordDay{Day: day}
		}
		if allowed = d.N < steamCMDRecordsADay; !allowed {
			return old, nil
		}
		d.N++
		b, err := json.Marshal(d)
		return string(b), err
	}); err != nil || !allowed {
		return
	}
	rec.LanguageGroup = feedback.NetworkLanguageGroup()
	send := a.sendSteamCMDRecord
	if send != nil { // tests: at once
		_ = send(context.Background(), rec)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if a.researchEnabled() { // consent again, just before it goes
			_ = feedback.UploadSteamCMDRecord(ctx, rec)
		}
	}()
}

// steamCMDEndOf is the run's end for the items it ran.
func steamCMDEndOf(ctx context.Context, r *steamCMDRecorder, ids []string, parsed map[string]workshopOutcome) string {
	end := steamCMDEnd(ctx, r != nil && r.timeout, ids, parsed)
	if !slices.Contains(feedback.SteamCMDEnds, end) {
		return "other"
	}
	return end
}

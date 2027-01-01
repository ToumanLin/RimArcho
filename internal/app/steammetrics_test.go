package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

const steamSummary = `{"stage":"steam-metrics","login":-1,"metadata":501,"manifest":1200,"first":123,"verify":4500,"retry":3,"switch":1,"stall":9,"name":"private","node":"private","account":"private","path":"private"}`

func TestSteamMetricsReceipt(t *testing.T) {
	raw := strings.Replace(steamSummary, `"manifest":1200`, `"manifest":-1`, 1)
	var e connectorEvent
	if err := decodeConnectorEvent([]byte(raw), &e); err != nil || e.metrics == nil || e.metrics.Manifest != -1 || e.Name != "" {
		t.Fatal(err, e)
	}
	for _, bad := range []string{
		strings.Replace(raw, `"stall":9`, `"stall":-1`, 1),
		strings.Replace(raw, `"first":123`, `"first":null`, 1),
		strings.Replace(raw, `"login":-1`, `"login":-2`, 1),
		`{"stage":"steam-metrics","manifest":-1}`,
	} {
		if err := decodeConnectorEvent([]byte(bad), &e); err != nil || e.metrics != nil {
			t.Fatal("bad metrics must not break the receipt or yield a sample", err, e)
		}
	}
	wire := raw + "\n" + `{"stage":"end","id":42,"code":3}`
	sc := bufio.NewScanner(strings.NewReader(wire))
	if code, ok := readSessionReceipt(sc, 42, func(connectorEvent) { t.Fatal("summary leaked into verify") }, func() {}); !ok || code != 3 {
		t.Fatal(code, ok)
	}
	var item connectorEvent
	if decodeConnectorEvent([]byte(`{"stage":"details","manifest":18446744073709551614}`), &item) != nil || item.Manifest != ^uint64(0)-1 {
		t.Fatal("lost unsigned revision", item)
	}
}

// TestRule17SteamMetricsWorkshop: a trailing summary stays with its batch,
// never substitutes for batch-end and never counts as another item. The
// final SteamCMD outcome remains separate from the RSC failure (17 §2.2).
func TestRule17SteamMetricsWorkshop(t *testing.T) {
	wire := `{"stage":"details","id":42,"manifest":500}
{"stage":"details","id":43,"manifest":501}
{"stage":"failed","id":42,"phase":"manifest","ms":800}
{"stage":"failed","id":43,"phase":"manifest","ms":800}
` + steamSummary + `
{"stage":"batch-end"}
{"stage":"batch-end","code":3}
`
	s := anonymousSession{out: bufio.NewScanner(strings.NewReader(wire))}
	job := warmJob{Op: "download", Items: []uint64{42, 43}}
	var rows []netcfg.Performance
	o := &workshopDelivery{start: time.Now(), update: true, emit: func(p netcfg.Performance) { rows = append(rows, p) }}
	d := workshopDownload{base: t.TempDir(), ids: []string{"42", "43"}, observation: o}
	run := func(_ context.Context, _, _ string, _ []string, _ string, emit func(connectorEvent)) error {
		return warmReceipt(&s, job, func(e connectorEvent) { e.sessionReused = true; emit(e) }, func() {})
	}
	if err := d.connectorBatch(run, "", d.ids, workshopObserver(nil), map[string]workshopOutcome{}); err != nil || len(rows) != 0 || o.samples != 2 {
		t.Fatal(err, rows, o.samples)
	}
	if err := warmReceipt(&s, job, func(connectorEvent) { t.Fatal("leftover event") }, func() {}); err != errWarmRejected {
		t.Fatal("lost batch boundary", err)
	}
	o.finish([]SubscribeItem{{Result: steamCMDDownloaded}, {Result: steamCMDDownloaded}}, nil)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	p := rows[0]
	if p.SteamKind != "workshop" || p.Action != "update" || p.Delivery != "fallback" || p.Result != "manifest" ||
		p.Connection != "reused" || p.Login != "na" || p.Metadata != "lt1s" || p.Manifest != "lt3s" ||
		p.First != "lt250ms" || p.Verify != "lt10s" || p.Retries != "2+" || p.Switches != "1" || p.Stalls != "2+" {
		t.Fatal(p)
	}
	raw, err := json.Marshal(p)
	if err != nil || strings.Contains(string(raw), "private") || strings.Contains(string(raw), "4500") {
		t.Fatal(string(raw), err)
	}
}

func TestSteamMetricsBatchIsolation(t *testing.T) {
	o := &workshopDelivery{}
	early := workshopBatchStats{delivery: o, start: time.Now(), phase: "login"}
	early.event(connectorEvent{Stage: "steam-metrics", sessionReused: true, metrics: &netcfg.SteamMetrics{Login: -1, Manifest: -1}})
	early.finish(false)
	if o.samples != 1 || o.timing.Result != "metadata" || o.timing.Manifest != "na" || o.timing.Connection != "reused" {
		t.Fatal(o)
	}
	// A local-only completion has no CDN sample. Its metrics must not
	// overwrite the selected observation of the preceding batch.
	next := workshopBatchStats{delivery: o, items: map[uint64]*connectorStats{}}
	next.event(connectorEvent{Stage: "complete", ID: 1, Reused: 50})
	next.event(connectorEvent{Stage: "steam-metrics", metrics: &netcfg.SteamMetrics{Login: 350}})
	next.finish(false)
	if o.samples != 1 || o.timing.Login != "na" {
		t.Fatal(o)
	}
}

func TestSteamMetricsAfterComplete(t *testing.T) {
	for _, summary := range []string{"", steamSummary + "\n"} {
		wire := `{"stage":"login","ms":700}
{"stage":"manifest","id":42,"ms":350}
{"stage":"progress","id":42,"ms":100}
{"stage":"complete","id":42,"bytes":4096,"ms":800}
` + summary + `{"stage":"batch-end"}`
		s := anonymousSession{out: bufio.NewScanner(strings.NewReader(wire))}
		o := &workshopDelivery{}
		b := workshopBatchStats{delivery: o, items: map[uint64]*connectorStats{}}
		err := warmReceipt(&s, warmJob{Op: "download", Items: []uint64{42}}, b.event, func() {})
		b.finish(false)
		p := o.timing
		if err != nil || o.samples != 1 || p.Result != "ok" || p.Size != "lt64k" || p.Connection != "fresh" {
			t.Fatal(err, o)
		}
		if summary == "" {
			if p.SteamKind != "" || p.First != "lt1s" || p.Login != "lt1s" {
				t.Fatal("changed legacy timings", p)
			}
		} else if p.SteamKind != "workshop" || p.First != "lt250ms" || p.Login != "na" {
			t.Fatal("missed trailing summary", p)
		}
	}
}

// TestRule17SteamMetricsGame: report one game outcome after helper exit,
// keeping donor bytes out of measured throughput and never turning a
// partial plan, cancellation or failed exit into a success (17 §2.2).
func TestRule17SteamMetricsGame(t *testing.T) {
	for _, tc := range []struct {
		complete         bool
		err              error
		result, delivery string
	}{
		{true, nil, "ok", "rsc"}, {false, nil, "chunks", "failed"},
		{true, io.ErrUnexpectedEOF, "chunks", "failed"}, {false, context.Canceled, "canceled", "canceled"},
	} {
		var g gameProgress
		g.observe(connectorEvent{Stage: "plan", Bytes: 3 << 20})
		g.observe(connectorEvent{Stage: "progress", MS: 300, Received: 100})
		g.observe(connectorEvent{Stage: "progress", MS: 2000, Received: 200})
		if tc.complete {
			g.observe(connectorEvent{Stage: "game-complete", MS: 3000, Received: 512 << 10, Reused: 5 << 19})
		}
		var rows []netcfg.Performance
		emit := func(p netcfg.Performance) { rows = append(rows, p) }
		g.report(emit, time.Minute, tc.err)
		if len(rows) != 0 {
			t.Fatal("legacy game invented timings")
		}
		var summary connectorEvent
		if err := decodeConnectorEvent([]byte(steamSummary), &summary); err != nil {
			t.Fatal(err)
		}
		g.observe(summary)
		g.report(nil, time.Minute, tc.err)
		g.report(emit, time.Minute, tc.err)
		if len(rows) != 1 {
			t.Fatal(rows)
		}
		p := rows[0]
		if p.SteamKind != "game" || p.Action != "download" || p.Result != tc.result || p.Delivery != tc.delivery ||
			p.Connection != "fresh" || p.Gap != "lt3s" || p.Verify != "lt10s" || p.Elapsed != "gte60s" {
			t.Fatal(p)
		}
		if tc.result == "ok" && (p.Size != "lt1m" || p.Rate != "lt1m" || p.Total != "lt10s") {
			t.Fatal(p)
		}
	}
}

// TestRule17SteamResearchYields: anonymous Workshop jobs hold a transfer slot
// only while active. Research waits during transfer but not for the idle pipe (17 §2.2).
func TestRule17SteamResearchYields(t *testing.T) {
	var w warmSteam
	defer w.close()
	in, err := os.CreateTemp(t.TempDir(), "job")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	wire := `{"stage":"details","id":42}
{"stage":"batch-end"}
`
	w.worker = anonymousSession{cmd: &exec.Cmd{Path: "fixture"}, cancel: func() {}, in: in, out: bufio.NewScanner(strings.NewReader(wire))}
	check := func(timeout time.Duration) error {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		release, err := netcfg.TransferSlot(netcfg.WithPriority(ctx, netcfg.PriorityResearch), false)
		if err == nil {
			release()
		}
		return err
	}
	calls := 0
	err = w.run(context.Background(), "fixture", warmJob{Op: "download", Items: []uint64{42}}, func(e connectorEvent) {
		calls++
		if err := check(30 * time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("research during transfer", err)
		}
	})
	if err != nil || calls != 1 || check(time.Second) != nil {
		t.Fatal("idle helper held the slot", calls, err)
	}
}

// TestRule17BatchBlocks: 17 §2.2. Count all batches, not just the one
// chosen for the item timing reservoir. Legacy summaries add no blocks.
func TestRule17BatchBlocks(t *testing.T) {
	var got netcfg.Performance
	d := &workshopDelivery{start: time.Now().Add(-time.Second), emit: func(p netcfg.Performance) { got = p }}
	for _, extra := range []string{",\"blocks\":{\"local\":8,\"https\":2,\"miss\":1,\"recovered\":1,\"bytes\":1048576}", "", ",\"blocks\":{\"local\":3,\"bytes\":1048576}"} {
		var ev connectorEvent
		if err := decodeConnectorEvent([]byte(strings.TrimSuffix(steamSummary, "}")+extra+"}"), &ev); err != nil {
			t.Fatal(err)
		}
		b := workshopBatchStats{delivery: d, reported: true}
		b.sample(netcfg.ConnectorTiming{Total: time.Second}.Bands("ok"))
		b.event(ev)
		b.finish(false)
	}
	d.finish([]SubscribeItem{{Result: connectorDownloaded}}, nil)
	if !strings.HasPrefix(got.Blocks, "11/2/1/1/") {
		t.Fatal(got.Blocks)
	}
}

package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/deps"
)

// TestRule11ConnectorRetryProgress: a failed lane immediately stops reporting
// progress. SteamCMD starts with fresh bytes but keeps the item weight (11 §1).
func TestRule11ConnectorRetryProgress(t *testing.T) {
	base := t.TempDir()
	d := workshopDownload{base: base, ids: []string{"8100", "8101"}, a: &App{}, op: &SubscribeOp{}}
	w := workshopObserver(nil)
	w.items = []TaskItem{{Ref: "ws:8100", State: ItemWait}, {Ref: "ws:8101", State: ItemWait}}
	var task Task
	w.changed = task.SetWorkshopProgress
	var first TaskItem
	w.step = func(id string, it TaskItem) {
		if id == "8100" {
			first = it
		}
	}
	fake := func(_ context.Context, _, _ string, _ []string, _ string, emit func(connectorEvent)) error {
		for _, id := range []uint64{8100, 8101} {
			emit(connectorEvent{Stage: "details", ID: id, Manifest: id, Bytes: 100})
			emit(connectorEvent{Stage: "manifest", ID: id})
			emit(connectorEvent{Stage: "progress", ID: id, Bytes: 90})
		}
		emit(connectorEvent{Stage: "failed", ID: 8100, Phase: "chunks"})
		if first.State != ItemWait || first.Step != "" || first.Got != 0 || first.Moved != 0 || first.Size != 100 {
			t.Fatal(first)
		}
		if task.Items[0].State != ItemWait || task.Items[1].State != ItemRun || task.Items[1].Got != 90 || task.Done != 0 {
			t.Fatal(task.Items)
		}
		emit(connectorEvent{Stage: "progress", ID: 8100, Bytes: 99})
		return io.ErrUnexpectedEOF
	}
	done := map[string]workshopOutcome{}
	if err := d.connectorBatch(fake, "", d.ids, w, done); err != io.ErrUnexpectedEOF || len(done) != 0 {
		t.Fatal(err, done)
	}
	for _, it := range task.Items {
		if it.State != ItemWait || it.Step != "" || it.Got != 0 || it.Moved != 0 {
			t.Fatal(it)
		}
	}
	// Exercise the fallback boundary even with bytes left by a prior attempt.
	w.items[0].State, w.items[0].Got, w.items[0].Moved = ItemFail, 90, 123
	prepared := false
	w.changed = func(items []TaskItem) {
		task.SetWorkshopProgress(items)
		if items[0].Step == SteamCMDPrepare {
			prepared = true
			if items[0].Got != 0 || items[0].Size != 100 || task.Frac != 0.9 {
				t.Fatal(items, task.Frac)
			}
		}
	}
	d.a.SteamCMDRun = func(string, []string) (string, error) {
		return "Success. Downloaded item 8100\nSuccess. Downloaded item 8101", nil
	}
	out, err := d.remainingProviders(filepath.Join(base, deps.SteamCMDExecutable()), "anonymous", w, done)
	if err != nil || !prepared || !out["8100"].confirmed || !out["8101"].confirmed {
		t.Fatal(err, prepared, out)
	}
}

// TestRule11ConnectorBatchCancel: cancellation keeps installed items, skips
// unfinished lanes and ignores buffered events after the stop (11 §1, 13 §1.3).
func TestRule11ConnectorBatchCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &workshopTransfer{ctx: ctx}
	d := workshopDownload{base: t.TempDir(), ids: []string{"8100", "8101", "8102", "8103"}, a: &App{}}
	for _, id := range d.ids {
		w.items = append(w.items, TaskItem{Ref: "ws:" + id, State: ItemWait})
	}
	done := map[string]workshopOutcome{}
	var published []TaskItem
	w.changed = func(items []TaskItem) {
		if ctx.Err() != nil && (items[1].State == ItemRun || items[2].State == ItemRun) {
			t.Fatal("published progress after cancellation", items)
		}
		published = items
	}
	fake := func(_ context.Context, _, dir string, _ []string, _ string, emit func(connectorEvent)) error {
		for _, id := range []string{"8100", "8101"} {
			about := filepath.Join(dir, id, "About")
			if err := os.MkdirAll(about, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(about, "About.xml"), []byte("fixture"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		for _, id := range []uint64{8100, 8101, 8102} {
			emit(connectorEvent{Stage: "details", ID: id, Manifest: id, Bytes: 100})
		}
		emit(connectorEvent{Stage: "manifest", ID: 8100})
		emit(connectorEvent{Stage: "manifest", ID: 8101})
		emit(connectorEvent{Stage: "complete", ID: 8100})
		cancel()
		emit(connectorEvent{Stage: "progress", ID: 8101, Bytes: 99})
		emit(connectorEvent{Stage: "complete", ID: 8101})
		emit(connectorEvent{Stage: "manifest", ID: 8102})
		return io.ErrUnexpectedEOF
	}
	if err := d.connectorBatch(fake, "", d.ids[:3], w, done); !errors.Is(err, context.Canceled) || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if len(done) != 1 || !done["8100"].confirmed || published[0].State != ItemOK {
		t.Fatal(done, published)
	}
	for _, it := range published[1:] {
		if it.State != ItemSkip || it.Step != "" || it.Moved != 0 || it.Got != 0 {
			t.Fatal(it)
		}
	}
	if err := d.connectorBatch(nil, "", d.ids[3:], w, done); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestWorkshopPreflightStopsBetweenBatches(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	a := &App{HTTP: &http.Client{Transport: workshopHTTP(func(*http.Request) (*http.Response, error) {
		calls++
		cancel()
		body := `{"response":{"publishedfiledetails":[{"publishedfileid":"8100","result":1}]}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	ids := make([]string, 101)
	ids[0] = "8100"
	if details := a.preflightWorkshop(ctx, ids); calls != 1 || details["8100"].Result != 1 {
		t.Fatal(calls, details)
	}
}

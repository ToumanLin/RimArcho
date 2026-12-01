package app_test

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A failed or cancelled check ends its watch before it returns and records its row as
// before; a failed one leaves the last check's report. Not parallel: it looks at every
// goroutine.
func TestCheckWatchEnds(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Mod{PackageID: "test.mod", Name: "Mod", Files: map[string]string{
		"Defs/A.xml": `<Defs><ThingDef><defName>A</defName></ThingDef></Defs>`}})
	e.WriteModsConfig("1.6", "ludeon.rimworld", "test.mod")
	e.AddEnv(false)
	e.MustRun("scan")
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	ended := func(what string) {
		t.Helper()
		buf := make([]byte, 4<<20)
		if s := string(buf[:runtime.Stack(buf, true)]); strings.Contains(s, "startWatch") {
			t.Errorf("%s: the watch still runs", what)
		}
	}
	newest := func() oplog.Row {
		t.Helper()
		rows, err := e.App.Ops.Recent(oplog.Query{Op: oplog.Check, Limit: 1})
		if err != nil || len(rows) != 1 {
			t.Fatal(rows, err)
		}
		return rows[0]
	}

	e.App.AnalyzeBackground = true // an automatic check records the same
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	ended("a good check")
	good := newest()
	rep, ok := e.App.CheckReportOf(good.ID)
	if !ok || rep.Defs == nil || rep.Defs.Enabled.Files == 0 || rep.GameSeen != "no" || !strings.Contains(good.Detail, "automatic") {
		t.Fatalf("report %+v of %+v", rep, good)
	}
	e.App.AnalyzeBackground = false

	undo := app.FailAnalysis(0)
	_, err := e.App.Analyze(nil)
	undo()
	if err == nil || newest().Result != oplog.Failed {
		t.Errorf("failed check: %v, %+v", err, newest())
	}
	ended("a failed check")
	if _, ok := e.App.CheckReportOf(good.ID); !ok {
		t.Error("a failed check replaced the last report")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.App.AnalyzeContext(ctx, nil); !errors.Is(err, context.Canceled) || newest().Result != oplog.Failed {
		t.Errorf("cancelled check: %v, %+v", err, newest())
	}
	ended("a cancelled check")
}

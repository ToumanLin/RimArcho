//go:build windows || cgo

package gui

import (
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

type benchOffline struct{}

func (benchOffline) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("benchmark is offline")
}

// commonOpsAPI opens the home for BenchmarkCommonOps: RIMARCHO_BENCH_HOME (a disposable
// copy: Save writes the game's ModsConfig.xml), else a synthetic home of
// RIMARCHO_BENCH_MODS Mods (default 1,354) with RIMARCHO_BENCH_ENABLED of them enabled
// (default 1,300).
func commonOpsAPI(b testing.TB) (*API, *app.App) {
	var a *app.App
	if home := os.Getenv("RIMARCHO_BENCH_HOME"); home != "" {
		var err error
		if a, err = app.Open(home); err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() { a.Close() })
	} else {
		n, enabled := 1354, 1300
		fmt.Sscan(os.Getenv("RIMARCHO_BENCH_MODS"), &n)
		fmt.Sscan(os.Getenv("RIMARCHO_BENCH_ENABLED"), &enabled)
		e := testkit.New(b)
		active := []string{"ludeon.rimworld"}
		for i := 0; i < n; i++ {
			pkg := fmt.Sprintf("bench.author%03d.mod%04d", i%200, i)
			m := testkit.Sample(pkg, fmt.Sprintf("Bench Mod %04d", i))
			if i > 10 && i%9 == 0 {
				m.Deps = []string{fmt.Sprintf("bench.author%03d.mod%04d", (i-5)%200, i-5)}
			}
			e.AddWorkshop(fmt.Sprint(3000000000+i), m)
			if i < enabled {
				active = append(active, pkg)
			}
		}
		e.WriteModsConfig("1.6.4633 rev1261", active...)
		e.AddEnv(false)
		e.MustRun("scan")
		a = e.App
	}
	a.HTTP = &http.Client{Transport: benchOffline{}}
	a.Launcher = func(string, []string, string) error { b.Fatal("launch attempted"); return nil }
	a.LazyLog, a.LogCacheOnly = true, true
	api := newAPI(a)
	b.Cleanup(api.Close)
	return api, a
}

// BenchmarkCommonOps times the Go side of players' common operations in the window (18 §2
// "Common operations"): a toggle, Save after it, Sort after three moves, Undo, and the
// workspace read each of them is followed by. The window's own timings (to the visible
// result) come from the memprobe drive; this is what pprof profiles.
//
//	go test ./internal/surface/gui -run '^$' -bench CommonOps -benchtime 3x -cpuprofile cpu.out
func BenchmarkCommonOps(b *testing.B) {
	if os.Getenv("RIMARCHO_SCALE_TESTS") == "" && os.Getenv("RIMARCHO_BENCH_HOME") == "" {
		b.Skip("set RIMARCHO_SCALE_TESTS=1 (synthetic) or RIMARCHO_BENCH_HOME (a disposable copy)")
	}
	api, a := commonOpsAPI(b)
	board := api.Board()
	if board.Error != "" {
		b.Fatal(board.Error)
	}
	if len(board.Cols[view.Active]) < 30 {
		b.Fatal("need a list")
	}
	id := board.Cols[view.Active][20].ID
	var req uint64
	read := func() {
		req++
		api.environment.mu.Lock()
		api.environment.readSeq = req
		seq := api.environment.seq
		api.environment.mu.Unlock()
		if r, _ := api.workspaceRead(req, seq); r == nil || r.Error != "" {
			b.Fatalf("workspace: %+v", r)
		}
	}
	toggle := func() {
		st, err := a.Loadout()
		if err != nil {
			b.Fatal(err)
		}
		col := view.Active
		if st.List.Index(id) < 0 {
			col = view.Inactive
		}
		if _, err := api.Toggle(int(col), []string{id}, nil); err != nil {
			b.Fatal(err)
		}
	}
	read()
	b.Run("toggle", func(b *testing.B) {
		for b.Loop() {
			toggle()
		}
	})
	b.Run("workspace-read", func(b *testing.B) {
		for b.Loop() {
			b.StopTimer()
			toggle()
			b.StartTimer()
			read()
		}
	})
	b.Run("save", func(b *testing.B) {
		for b.Loop() {
			b.StopTimer()
			toggle()
			if os.Getenv("RIMARCHO_BENCH_IDLE") != "" {
				time.Sleep(4 * time.Second) // the edit's background refresh ends first
			}
			b.StartTimer()
			o, err := api.Run(view.ListSave)
			if err != nil || len(o.Refused) > 0 {
				b.Fatalf("save: %v %v", err, o.Refused)
			}
		}
	})
	// what the window waits for after w: the save and the read that redraws the list,
	// 1.5 s after the edit (the edit's own refresh may still run)
	b.Run("save-and-read", func(b *testing.B) {
		for b.Loop() {
			b.StopTimer()
			toggle()
			time.Sleep(1500 * time.Millisecond)
			b.StartTimer()
			o, err := api.Run(view.ListSave)
			if err != nil || len(o.Refused) > 0 {
				b.Fatalf("save: %v %v", err, o.Refused)
			}
			read()
		}
	})
	// the reads the window makes after each edit (the details pane, the bar's counts, the
	// rules card, the running game), each after a fresh edit
	for _, r := range []struct {
		name string
		call func() error
	}{
		{"detail", func() error { _, err := api.Detail(id, false, false, false); return err }},
		{"barfilter", func() error { _, err := api.BarFilter("", nil, false); return err }},
		{"rules", func() error { _, err := api.Rules(); return err }},
		{"live", func() error { _, err := api.Live(); return err }},
	} {
		b.Run("read-"+r.name, func(b *testing.B) {
			for b.Loop() {
				b.StopTimer()
				toggle()
				b.StartTimer()
				if err := r.call(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	b.Run("undo", func(b *testing.B) {
		for b.Loop() {
			b.StopTimer()
			toggle()
			b.StartTimer()
			if _, err := api.Undo(); err != nil {
				b.Fatal(err)
			}
		}
	})
	// a list switch (18 §2 "List switch"): another list made current, then the page's read;
	// RIMARCHO_BENCH_PLANS names the two plan ids (default: the current one and a new copy)
	b.Run("switch", func(b *testing.B) {
		plans := switchPlans(b, api, a)
		i := 0
		for b.Loop() {
			i++
			if _, err := api.OpenPlan(plans[i%2]); err != nil {
				b.Fatal(err)
			}
			read()
		}
	})
	b.Run("sort", func(b *testing.B) {
		for b.Loop() {
			b.StopTimer()
			if _, err := api.MoveBy([]string{id}, 3); err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
			o, err := api.Run(view.ListSort)
			if err != nil || len(o.Refused) > 0 {
				b.Fatalf("sort: %v %v", err, o.Refused)
			}
		}
	})
}

func switchPlans(b *testing.B, api *API, a *app.App) [2]int64 {
	var p [2]int64
	if n, _ := fmt.Sscan(os.Getenv("RIMARCHO_BENCH_PLANS"), &p[0], &p[1]); n == 2 {
		return p
	}
	st, err := a.Loadout()
	if err != nil {
		b.Fatal(err)
	}
	p[0] = st.Plan.ID
	if out, code := cmds.Execute(a, []string{"plan", "new", "second", "--from", "current"}); code != cmds.ExitOK {
		b.Fatalf("plan new: %s", out)
	}
	if st, err = a.Loadout(); err != nil {
		b.Fatal(err)
	}
	p[1] = st.Plan.ID
	if p[1] == p[0] {
		b.Skip("no second list")
	}
	return p
}

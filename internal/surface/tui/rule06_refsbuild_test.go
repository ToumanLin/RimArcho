package tui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 06 §5: when a check ends the terminal shows its result without waiting, on the screen's own
// goroutine, for the reference index the newest log needs; the log is read once it is built.
func TestRule06CheckResultBeforeTheReferenceIndex(t *testing.T) {
	e, _ := fixture(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Asker"), testkit.Mod{PackageID: "tester.asker", Name: "Asker", Files: map[string]string{
		"Defs/A.xml": "<Defs><ThingDef><defName>Asker_Bench</defName><costList><Gone_Steel>5</Gone_Steel></costList></ThingDef></Defs>"}})
	e.MustRun("scan")
	e.MustRun("enable", "pkg:tester.asker")
	log := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(log, "RimWorld 1.6.4633 rev1261\n\nCould not resolve cross-reference: No Verse.ThingDef named Gone_Steel found to give to Verse.ThingDefCountClass Verse.ThingDefCountClass\n\n")
	if err := os.Chtimes(log, e.Now(), e.Now()); err != nil {
		t.Fatal(err)
	}
	m := direct(t, e, 160, 46)
	m.app.LazyLog, m.app.LogCacheOnly = false, false
	defer m.app.Refs.Close()
	release := make(chan struct{})
	m.app.RefIndexRunner = func(ctx context.Context, from *app.App) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
		}
		r, err := from.ReadSession()
		if err != nil {
			return err
		}
		defer r.Close()
		r.Refs = nil // the child's own App
		_, err = r.BuildRefIndex()
		return err
	}
	if err := app.InProcessAnalyze(m.app.AnalyzeFrom(""), nil); err != nil {
		t.Fatal(err)
	}
	m.analyzing, m.analyzeClock = true, app.NewCheckClock()
	_, built := m.update(analyzeDoneMsg{})
	if built == nil || m.analyzing || m.prob.never || m.prob.stale || !m.prob.logPending {
		t.Fatalf("after the check: build %v, never %v, stale %v, log pending %v", built != nil, m.prob.never, m.prob.stale, m.prob.logPending)
	}
	close(release)
	var drain func(tea.Cmd)
	drain = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				drain(c)
			}
		case refsDoneMsg, bgMsg:
			_, next := m.update(msg)
			drain(next)
		}
	}
	drain(built)
	if m.prob.logPending {
		t.Fatal("the log was not read after the index was built")
	}
}

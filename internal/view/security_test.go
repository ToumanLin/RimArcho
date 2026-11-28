package view_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 05 §5.7, 09 §2: a Mod whose code downloads a file and starts it is a high security finding
// in Can it run, and the window asks before launching; disabling it ends the question.
func TestSecurityLaunchAsk(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "sec", "SecDownloadrun.dll"))
	if err != nil {
		t.Fatal(err)
	}
	e.AddWorkshop("1002", testkit.Mod{PackageID: "tester.fixer", Name: "Fixer", Files: map[string]string{"Assemblies/Fixer.dll": string(b)}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.fixer")
	e.AddEnv(false)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("scan")
	if _, _, err := e.App.SecurityScanLibrary(time.Minute); err != nil {
		t.Fatal(err)
	}
	if out := e.MustRun("security", "pkg:tester.fixer"); !strings.Contains(out, "download-run") {
		t.Fatalf("security:\n%s", out)
	}
	// the window's "see what it can do" names the mod once
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	fixer, err := st.Ix.ResolveOne("pkg:tester.fixer")
	if err != nil {
		t.Fatal(err)
	}
	ref := st.Ix.Ref(fixer.ID)
	if got := view.Humanize(st, "security: "+ref+" Fixer  high risk"); got != "security: Fixer  high risk" {
		t.Fatalf("humanized %q", got)
	}
	if got := view.Humanize(st, ref+" Fixers"); got != "Fixer Fixers" {
		t.Fatalf("humanized %q", got)
	}
	o := view.RunAsking(e.App, view.ListLaunch)
	if len(o.Confirm) != 2 || !strings.Contains(o.Confirm[1], "Fixer can download files and start programs") || len(e.Launched) != 0 {
		t.Fatalf("question %+v, launched %v", o, e.Launched)
	}
	// the window's question: each Mod with its level, and disabling them is an action
	if len(o.Security) != 1 || o.Security[0].Level != "high" || o.Disable == nil || len(o.Disable.Refs) != 1 {
		t.Fatalf("security question %+v disable %+v", o.Security, o.Disable)
	}
	// see what it can do: sentences and evidence, no rule codes or commands
	panel, err := view.BuildSecurityPanel(e.App, "pkg:tester.fixer")
	if err != nil {
		t.Fatal(err)
	}
	if panel.Level != "high" || len(panel.Findings) != 1 || panel.Findings[0].Start != "Updater.Init" || len(panel.Caps) == 0 {
		t.Fatalf("panel %+v", panel)
	}
	ev := panel.Findings[0].Evidence
	if len(ev) == 0 || ev[0].Where != "Updater.Fetch" || !strings.HasPrefix(ev[0].What, "System.Net.WebClient") {
		t.Fatalf("evidence %+v", ev)
	}
	if strings.Contains(panel.Findings[0].Text, "download-run") || strings.Contains(panel.Title+panel.Note, "archo ") {
		t.Fatalf("panel shows codes or commands: %+v", panel)
	}
	// the default: disable them, then the launch asks nothing
	if _, err := view.Do(e.App, *o.Disable, 0); err != nil {
		t.Fatal(err)
	}
	if o := view.RunAsking(e.App, view.ListLaunch); o.Confirm != nil || len(e.Launched) != 1 {
		t.Fatalf("asked with the mod disabled %+v", o)
	}
}

func secDLL(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "sec", name+".dll"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func secCodes(t *testing.T, e *testkit.Env) map[string]*app.Problem {
	t.Helper()
	if _, _, err := e.App.SecurityScanLibrary(time.Minute); err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*app.Problem{}
	for _, p := range ps.List {
		if strings.HasPrefix(p.Code, "security.") {
			out[p.Code] = p
		}
	}
	return out
}

// 05 §5.7: what clean Mods do gives no finding and no launch question; an update that adds a
// download-and-run is high and says it is new; a near copy of another installed Mod that adds
// it is a modified copy.
func TestSecurityLevelsInTheList(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("2001", testkit.Mod{PackageID: "tester.noisy", Name: "Noisy", Files: map[string]string{"Assemblies/Noisy.dll": secDLL(t, "SecNoisy")}})
	e.AddWorkshop("2002", testkit.Mod{PackageID: "tester.base", Name: "Base", Files: map[string]string{"Assemblies/Base.dll": secDLL(t, "SecCopybase")}})
	dir := e.AddWorkshop("2003", testkit.Mod{PackageID: "tester.fork", Name: "Fork", Files: map[string]string{"Assemblies/Fork.dll": secDLL(t, "SecCopybase")}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.noisy", "tester.base", "tester.fork")
	e.AddEnv(false)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("scan")
	if got := secCodes(t, e); len(got) != 0 {
		t.Fatalf("clean mods have security findings: %v", got)
	}
	if o := view.RunAsking(e.App, view.ListLaunch); o.Confirm != nil {
		t.Fatalf("asked for clean mods: %+v", o)
	}
	// the fork's update adds a download that it starts
	e.Launched = nil
	e.WriteFile(filepath.Join(dir, "Assemblies", "Fork.dll"), secDLL(t, "SecCopyextra"))
	e.Advance(time.Hour)
	e.MustRun("scan")
	got := secCodes(t, e)
	run, copy := got["security.download-run"], got["security.modified-copy"]
	if run == nil || run.Severity != "error" || run.Confidence != "likely" {
		t.Fatalf("download-run %+v", run)
	}
	newIn := false
	for _, ev := range run.Evidence {
		newIn = newIn || ev.Text == app.NewInUpdate
	}
	if !newIn || copy == nil || len(copy.Subjects) != 2 {
		t.Fatalf("new in update %v, copy %+v", newIn, copy)
	}
}

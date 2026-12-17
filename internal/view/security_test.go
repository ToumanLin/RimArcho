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
	// the window's "See what it can do" names the mod once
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
		if strings.HasPrefix(p.Code, "security.") && p.Code != app.CodeSecurityNetwork {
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

// 05 §5.7, 16 §5: a clean Mod whose code uses the network is one worth-knowing line, not
// counted, quiet (Dim: the summary's worth-knowing count leaves it out, decision 2026-12-11
// Q1) and not asked about at launch; at start when the game runs that code at start.
func TestNetworkIsWorthKnowing(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("3001", testkit.Mod{PackageID: "tester.start", Name: "Starter", Files: map[string]string{"Assemblies/Start.dll": secDLL(t, "SecNetstart")}})
	e.AddWorkshop("3002", testkit.Mod{PackageID: "tester.benign", Name: "Benign", Files: map[string]string{"Assemblies/Benign.dll": secDLL(t, "SecBenign")}})
	e.AddWorkshop("3003", testkit.Mod{PackageID: "tester.fixer", Name: "Fixer", Files: map[string]string{"Assemblies/Fixer.dll": secDLL(t, "SecDownloadrun")}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.start", "tester.benign", "tester.fixer")
	e.AddEnv(false)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("scan")
	if _, _, err := e.App.SecurityScanLibrary(time.Minute); err != nil {
		t.Fatal(err)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, it := range checkedNeeds(t, e.App, st, ps).Items {
		if it.Kind != app.CodeSecurityNetwork {
			continue
		}
		if it.Counted || !it.Dim || it.Section != view.SectionHint || it.Status != view.StatusHint {
			t.Errorf("%q: counted %v dim %v section %d status %d", it.Text, it.Counted, it.Dim, it.Section, it.Status)
		}
		texts = append(texts, it.Text)
	}
	// the Mod with a high finding says what it can do there; no network line of its own
	if strings.Join(texts, "|") != "Starter uses the network when the game starts|Benign uses the network" &&
		strings.Join(texts, "|") != "Benign uses the network|Starter uses the network when the game starts" {
		t.Fatalf("network items %q", texts)
	}
	if out := e.MustRun("problems"); !strings.Contains(out, "security.network") {
		t.Fatalf("problems:\n%s", out)
	}
}

// 05 §5.7 "Modified copies": a re-upload of another installed Mod, with its packageId and DLLs
// and one DLL added that runs a hidden program from memory (the re-uploads of 2026-12-06), is
// memory-run high and a modified copy naming the original; a Mod that shares only one DLL with
// it is not the original.
func TestReuploadWithAddedDLL(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("4001", testkit.Mod{PackageID: "author.tweaks", Name: "Tweaks", Files: map[string]string{
		"Assemblies/Tweaks.dll": secDLL(t, "SecCopybase"), "Assemblies/Helper.dll": secDLL(t, "SecBenign")}})
	e.AddWorkshop("4002", testkit.Mod{PackageID: "other.mod", Name: "Other", Files: map[string]string{"Assemblies/Helper.dll": secDLL(t, "SecBenign"), "Assemblies/Own.dll": secDLL(t, "SecNoisy")}})
	// (the real re-uploads kept the original's packageId; two in one folder, the game loads one)
	e.AddWorkshop("4003", testkit.Mod{PackageID: "author.tweaksplus", Name: "Tweaks (re-upload)", Files: map[string]string{
		"Assemblies/Tweaks.dll": secDLL(t, "SecCopybase"), "Assemblies/Helper.dll": secDLL(t, "SecBenign"), "Assemblies/Maple.dll": secDLL(t, "SecMemload")}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("scan")
	e.MustRun("enable", "ws:4003")
	got := secCodes(t, e)
	run, copy := got["security.memory-run"], got["security.modified-copy"]
	if run == nil || run.Severity != "error" {
		t.Fatalf("memory-run %+v (all %v)", run, got)
	}
	if copy == nil || len(copy.Subjects) != 2 || !strings.Contains(copy.Claim, "Maple.dll") {
		t.Fatalf("copy %+v", copy)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	orig, err1 := st.Ix.ResolveOne("ws:4001")
	other, err2 := st.Ix.ResolveOne("ws:4002")
	if err1 != nil || err2 != nil || !strings.Contains(strings.Join(copy.Subjects, " "), orig.ID) || strings.Contains(strings.Join(copy.Subjects, " "), other.ID) {
		t.Fatalf("copy subjects %v, want the original: %s %+v", copy.Subjects, copy.Claim, copy.Evidence)
	}
}

// 05 §4.3 security.modified-copy, GitHub #90: a Mod that meets a rule in its own DLL and also
// ships another build of a library a second Mod ships (an AI agent Mod with Roslyn in Lib/) is
// not a modified copy of that second Mod, even when its build can do more: the near copy has
// to be a DLL behind the Mod's medium or high rules.
func TestCopyOnlyOfTheDLLBehindTheRule(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("5001", testkit.Mod{PackageID: "author.furniture", Name: "Furniture", Files: map[string]string{
		"Assemblies/Furniture.dll": secDLL(t, "SecToolkit")}})
	e.AddWorkshop("5002", testkit.Mod{PackageID: "author.agent", Name: "Agent", Files: map[string]string{
		"Assemblies/Agent.dll": secDLL(t, "SecDownloadrun"), "Lib/Roslyn.dll": secDLL(t, "SecCopylib"),
		"Lib/Decompiler.dll": secDLL(t, "SecBenign"), "Lib/Scripting.dll": secDLL(t, "SecBenign")}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "author.furniture", "author.agent")
	e.AddEnv(false)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("scan")
	got := secCodes(t, e)
	if got["security.download-run"] == nil {
		t.Fatalf("the agent's own rule is gone: %v", got)
	}
	if p := got["security.modified-copy"]; p != nil {
		t.Fatalf("a shared library made the agent a modified copy: %s %+v", p.Claim, p.Evidence)
	}
}

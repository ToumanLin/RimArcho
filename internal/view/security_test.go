package view_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	e.MustRun("disable", "pkg:tester.fixer")
	if o := view.RunAsking(e.App, view.ListLaunch); o.Confirm != nil || len(e.Launched) != 1 {
		t.Fatalf("asked with the mod disabled %+v", o)
	}
}

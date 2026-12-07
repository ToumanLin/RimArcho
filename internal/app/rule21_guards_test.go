package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 21 §3.3: an apply is refused when the Mod is not in the current plan, has no texture of
// the look, lacks a named slot, or names a mask slot; a refused apply writes no choice.
func TestRule21ApplyRefusals(t *testing.T) {
	t.Parallel()
	e := looksEnv(t)
	e.MustRun("disable", "pkg:looks.b")
	cases := []struct {
		name, look, from string
		slots            []string
		want             string
	}{
		{"not in the plan", gunLook, "pkg:looks.b", nil, "is not in plan:"},
		{"a slot the Mod lacks", hatLook, "pkg:looks.c", []string{"north"}, "has no slot north"},
		{"a mask slot", gunLook, "pkg:looks.a", []string{"south_mask"}, "is a mask"},
	}
	for _, tc := range cases {
		_, err := e.App.LooksApply(context.Background(), tc.look, tc.from, tc.slots, app.LooksPlan, false)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err %v, want %q", tc.name, err, tc.want)
		}
	}
	e.MustRun("enable", "pkg:looks.b")
	// B ships the gun but not the hat.
	if _, err := e.App.LooksApply(context.Background(), hatLook, "pkg:looks.b", nil, app.LooksPlan, false); err == nil || !strings.Contains(err.Error(), "has no texture of the look") {
		t.Errorf("a Mod without the look's textures: %v", err)
	}
	if rows, _ := e.App.Store.LookChoices(); len(rows) != 0 {
		t.Fatalf("a refused apply wrote choices: %+v", rows)
	}
}

// 21 §4 "Contents": a read-only file is always copied, never hard-linked, because deleting
// a link to it would clear the attribute the Mod's file shares.
func TestRule21ReadOnlyFileIsCopied(t *testing.T) {
	t.Parallel()
	e := looksEnv(t)
	ro := filepath.Join(e.Workshop, "1001", "Textures", "Things", "Item", "Gun_north.png")
	if err := os.Chmod(ro, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(ro, 0o644) })
	r := applyLook(t, e, gunLook, "pkg:looks.a", app.LooksPlan)
	if r.Build == nil || r.Build.Links != 2 || r.Build.Copies != 1 {
		t.Fatalf("build: %+v", r.Build)
	}
	rec, _ := e.App.Store.LookFiles()
	for _, f := range rec {
		if strings.HasSuffix(f.Rel, "Gun_north.png") && f.Linked {
			t.Fatalf("the read-only file was linked: %+v", f)
		}
	}
	if fi, err := os.Stat(ro); err != nil || fi.Mode().Perm()&0o200 != 0 {
		t.Fatalf("the Mod's file lost its read-only attribute: %v", err)
	}
}

// 21 §4 "Where": the looks directory must not contain or be contained by the data
// directory; such a folder is refused and nothing is written there.
func TestRule21LooksDirOverlapRefused(t *testing.T) {
	t.Parallel()
	e := looksEnv(t)
	inside := filepath.Join(e.App.Home, "looks-here")
	e.MustRun("config", "set", "looks.dir", inside)
	_, err := e.App.LooksApply(context.Background(), gunLook, "pkg:looks.a", nil, app.LooksPlan, false)
	if err == nil || !strings.Contains(err.Error(), "overlaps") {
		t.Fatalf("a looks folder inside the data directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(inside, "Looks")); err == nil {
		t.Fatal("the generated Mod was written inside the data directory")
	}
}

// 21 §3.4: a choice whose look is no longer in the plan's index is broken while its Mod is
// in the plan and asleep otherwise; `archo looks` lists it in a section of its own with the
// undo command (app.LooksState.Absent).
func TestRule21AbsentChoices(t *testing.T) {
	t.Parallel()
	e := looksEnv(t)
	applyLook(t, e, gunLook, "pkg:looks.a", app.LooksPlan)
	for _, dir := range []string{filepath.Join(e.Workshop, "1001"), filepath.Join(e.Workshop, "1002"), filepath.Join(e.Game, "Mods", "C")} {
		for _, f := range []string{"Gun_south.png", "Gun_north.png", "Gun_southm.png"} {
			os.Remove(filepath.Join(dir, "Textures", "Things", "Item", f))
		}
	}
	ls := looksOf(t, e)
	abs := ls.Absent()
	if len(abs) != 1 || abs[0].ID != gunLook || len(abs[0].Choices) != 1 || abs[0].Choices[0].State != "broken" || ls.Broken != 1 {
		t.Fatalf("absent with its Mod in the plan: %+v (broken %d)", abs, ls.Broken)
	}
	out := e.MustRun("looks")
	if !strings.Contains(out, "choices whose look is not in this plan now") || !strings.Contains(out, "archo looks undo "+gunLook+" --scope plan") {
		t.Fatalf("archo looks does not list the absent choice:\n%s", out)
	}
	e.MustRun("disable", "pkg:looks.a")
	ls = looksOf(t, e)
	if abs := ls.Absent(); len(abs) != 1 || abs[0].Choices[0].State != "asleep" || ls.Asleep != 1 {
		t.Fatalf("absent without its Mod: %+v", abs)
	}
}

// 21 §4: RimArcho Looks Preference's About.xml lists the supported versions 1.5, 1.6 and
// 1.7, as Archo Monitor's.
func TestRule21GeneratedAboutVersions(t *testing.T) {
	t.Parallel()
	e := looksEnv(t)
	applyLook(t, e, gunLook, "pkg:looks.a", app.LooksPlan)
	about, err := os.ReadFile(filepath.Join(looksModDir(e), "About", "About.xml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"<li>1.5</li>", "<li>1.6</li>", "<li>1.7</li>"} {
		if !strings.Contains(string(about), v) {
			t.Fatalf("About.xml lacks %s:\n%s", v, about)
		}
	}
}

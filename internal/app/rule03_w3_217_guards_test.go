package app_test

// Wave-3 guards (w3-03-217-full) for 03 rows whose guard was judged by reading
// (docs/prune/rules/03.tsv).

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 03 §3.5: a game copy shares the game's default user data folder unless own saves are
// asked for, which give it a folder of its own.
func TestRule03GameCopySavesSharedUnlessOwn(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	shared, err := e.App.CopyGame(context.Background(), app.CopyGameSpec{From: "main", Dir: filepath.Join(e.Root, "Games", "Shared copy")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if env.PathKey(shared.Env.UserDataRoot) != env.PathKey(e.App.DefaultUserData(shared.Env.GameRoot)) && shared.Env.UserDataRoot != "" {
		t.Fatalf("a plain copy has user data %q, want the default", shared.Env.UserDataRoot)
	}
	own, err := e.App.CopyGame(context.Background(), app.CopyGameSpec{From: "main", Dir: filepath.Join(e.Root, "Games", "Own copy"), OwnSaves: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if own.Env.UserDataRoot == "" || env.PathKey(own.Env.UserDataRoot) == env.PathKey(e.App.DefaultUserData(own.Env.GameRoot)) {
		t.Fatalf("an own-saves copy has user data %q, want a folder of its own", own.Env.UserDataRoot)
	}
}

// 03 §3.2 item 4: when Steam moved the Workshop folder and at least 80% of its Mod folders
// are Workshop IDs RimArcho knew there, the folder is followed at once, without the sample
// check: items re-downloaded with changed content still bind.
func TestRule03SteamWorkshopOfKnownIDsBindsAtOnce(t *testing.T) {
	t.Parallel()
	e, _ := reinstallSetup(t)
	lib2 := filepath.Join(e.Root, "Lib2")
	_, ws := reinstallElsewhere(e, lib2, false)
	for i := 0; i < 3; i++ {
		id := fmt.Sprint(2000 + i)
		e.Remove(filepath.Join(ws, id))
		e.WriteMod(filepath.Join(ws, id), testkit.Mod{PackageID: "tester.w" + id, Name: "W" + id, Author: "Tester", Files: map[string]string{
			fmt.Sprintf("Defs/Updated%d.xml", i): fmt.Sprintf("<Defs><ThingDef><defName>Updated%d</defName></ThingDef></Defs>", i),
			"Textures/New.png":                   "png" + id,
		}})
	}
	out := e.MustRun("scan")
	if s := sourceRoot(t, e, source.Workshop); env.PathKey(s.Root) != env.PathKey(ws) || s.Status != source.StatusOK {
		t.Fatalf("workshop source %s %s, want %s ok\n%s", s.Root, s.Status, ws, e.Scrub(out))
	}
	// 03 §3.2: archo scan prints a steam: line per followed folder (the game and its
	// Workshop folder here).
	n := 0
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "steam:") {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("steam: lines = %d, want 2\n%s", n, e.Scrub(out))
	}
}

// 03 §2.1: on-disk IDs never change; id_alias records merged-away IDs and pack.json is read
// through it (an entry naming a merged-away Instance or Lineage reads as the kept one).
func TestRule03PackReadThroughIDAlias(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("save")
	e.MustRun("pack", "build", "first")
	p, err := e.App.ReadPack("first")
	if err != nil {
		t.Fatal(err)
	}
	var inst, lin string
	for _, pe := range p.Entries {
		if pe.PackageID == "tester.a" {
			inst, lin = pe.Instance, pe.Lineage
		}
	}
	if inst == "" || lin == "" {
		t.Fatalf("fixture: no A entry with IDs in %+v", p.Entries)
	}
	file := filepath.Join(e.App.PacksDir(), "first", "pack.json")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	// The pack as written before a merge: it names IDs that were merged away since.
	s := strings.ReplaceAll(strings.ReplaceAll(string(b), inst, "rule03w3finstold"), lin, "rule03w3flinold")
	if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.Store.DB.Exec(`INSERT INTO id_alias(old_id,new_id,kind) VALUES('rule03w3finstold',?,'instance'),('rule03w3flinold',?,'lineage')`, inst, lin); err != nil {
		t.Fatal(err)
	}
	p, err = e.App.ReadPack("first")
	if err != nil {
		t.Fatal(err)
	}
	for _, pe := range p.Entries {
		if pe.PackageID == "tester.a" && (pe.Instance != inst || pe.Lineage != lin) {
			t.Fatalf("pack entry read through id_alias: instance %q lineage %q, want %q %q", pe.Instance, pe.Lineage, inst, lin)
		}
	}
	if after, _ := os.ReadFile(file); string(after) != s {
		t.Fatal("reading the pack rewrote pack.json")
	}
}

package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 10 §3 "_Archo_ links": a pack launch leaves the plan's _Archo_ links of other packages
// alone; they are absent from the pack's list.
func TestRule10PackLaunchLeavesArchoLinks(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), testkit.Sample("tester.cmd", "CmdOnly"))
	e.WriteMod(filepath.Join(e.SteamCMD, "9999"), testkit.Sample("tester.other", "CmdOther"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	e.MustRun("save")
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("pack", "build", "p")
	e.MustRun("enable", refOf(t, e, "CmdOther", ""))
	e.MustRun("save")
	other := filepath.Join(e.Game, "Mods", "_Archo_steamcmd_9999")
	if _, err := os.Lstat(other); err != nil {
		t.Fatalf("fixture: the plan's link: %v", err)
	}
	r, err := e.App.LaunchPack("p", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(other); err != nil {
		t.Fatal("the pack launch removed the plan's _Archo_ link")
	}
	for _, tok := range r.Tokens {
		if strings.Contains(tok, "tester.other") {
			t.Fatalf("the plan's link is in the pack's list: %v", r.Tokens)
		}
	}
}

// 10 §4: removing a pack is refused while another tool's link points into it, and the dry
// run lists the pack folder and the links it would detach. (Owned links in every known
// game are detached: TestIncomingPackRemoveAcrossGames.)
func TestRule10PackRemoveForeignLinkBlocks(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("pack", "build", "held")
	p, err := e.App.ReadPack("held")
	if err != nil {
		t.Fatal(err)
	}
	var folder string
	for _, pe := range p.Entries {
		if !pe.Official {
			folder = pe.Folder
		}
	}
	dir := filepath.Join(e.App.PacksDir(), "held")
	own := "!ArchoPack_held_" + folder
	e.Junction(filepath.Join(e.Game, "Mods", own), filepath.Join(dir, "mods", folder))
	out := e.MustRun("pack", "remove", "held", "--dry-run")
	if !strings.Contains(out, dir) || !strings.Contains(out, own) {
		t.Fatalf("dry run:\n%s", out)
	}
	e.Junction(filepath.Join(e.Game, "Mods", "OtherTool_Link"), filepath.Join(dir, "mods", folder))
	e.App.TrashFunc = func(p string) error { return os.RemoveAll(p) }
	if out, code := e.Run("pack", "remove", "held"); code == 0 || !strings.Contains(out, "OtherTool_Link") {
		t.Fatalf("a foreign link did not block: exit %d\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "pack.json")); err != nil {
		t.Fatal("the refused removal removed the pack")
	}
}

// rule10StopEnc stands for todds: it asks for a stop through the stop file and then waits
// for the run to cancel it.
type rule10StopEnc struct {
	stop  string
	calls int
}

func (f *rule10StopEnc) Encode(ctx context.Context, files []string, scale int, mips bool) error {
	f.calls++
	os.WriteFile(f.stop, nil, 0o644)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(5 * time.Second):
		return nil
	}
}

// 10 §2 "Texture optimization": a conversion stops when textures.stop is placed in the data
// directory (the window's background child is stopped this way).
func TestRule10TexturesStopFile(t *testing.T) {
	t.Parallel()
	e, _, _ := texSetup(t)
	enc := &rule10StopEnc{stop: e.App.TextureStopFile()}
	e.App.TextureEncoder = enc
	if filepath.Dir(enc.stop) != e.App.Home || filepath.Base(enc.stop) != "textures.stop" {
		t.Fatalf("stop file: %s", enc.stop)
	}
	start := time.Now()
	r, err := e.App.OptimizeTextures(app.TextureRun{Refs: []string{"pkg:tester.tex"}})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Stopped || time.Since(start) > 4*time.Second {
		t.Fatalf("not stopped by the file: stopped %v after %v", r.Stopped, time.Since(start))
	}
	if _, err := os.Stat(enc.stop); err == nil {
		t.Fatal("the stop file stayed")
	}
}

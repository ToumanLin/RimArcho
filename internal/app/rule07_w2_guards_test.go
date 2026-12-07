package app_test

// Wave-2 guards for 07 rules that were kept as text (docs/prune/rules/07.tsv).

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §2.1: enable notes a Mod that is already enabled and puts a Mod in place of the
// missing entry of its packageId (also its _steam form); disable takes pkg:<id> for a
// missing <id>_steam entry and notes a ref that was not enabled.
func TestRule07EnableDisableNotices(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	// C is only in the SteamCMD folder, which the game does not read: its entry stays missing.
	e.WriteMod(filepath.Join(e.SteamCMD, "4444"), testkit.Sample("tester.c", "C"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.c", "brrainz.harmony", "tester.a", "gone.mod_steam")
	scanNow(t, e)
	if got := joined(active(t, e)); got != "Core, ?tester.c, Harmony, A, ?gone.mod_steam" {
		t.Fatalf("start: %s", got)
	}
	r, err := e.App.Enable([]string{refOf(t, e, "A", "")}, app.Placement{})
	if err != nil || len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "is already enabled") {
		t.Fatalf("enable an enabled Mod: %v %+v", err, r)
	}
	e.MustRun("enable", refOf(t, e, "C", ""))
	if got := joined(active(t, e)); got != "Core, C, Harmony, A, ?gone.mod_steam" {
		t.Fatalf("C should replace its missing entry in place: %s", got)
	}
	e.MustRun("disable", "pkg:gone.mod")
	if got := joined(active(t, e)); got != "Core, C, Harmony, A" {
		t.Fatalf("pkg:gone.mod should drop gone.mod_steam: %s", got)
	}
	if out := e.MustRun("disable", "pkg:gone.mod"); !strings.Contains(out, "pkg:gone.mod was not enabled") {
		t.Fatalf("second disable gives no notice:\n%s", out)
	}
}

// 07 §2.1: move needs a position and refuses a disabled Mod, pointing to enable; swap
// with one ref takes the only other loadable Instance, works with the refs in either
// order, and refuses Instances of different Lineages, pointing to lineage merge.
func TestRule07MoveAndSwapRefusals(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "A local"), testkit.Sample("tester.a", "A"))
	scanNow(t, e)
	if out, code := e.Run("move", refOf(t, e, "Harmony", "")); code == 0 || !strings.Contains(out, "say where") {
		t.Fatalf("move without a position: exit %d\n%s", code, out)
	}
	b := refOf(t, e, "B", "")
	if out, code := e.Run("move", b, "--to", "1"); code == 0 || !strings.Contains(out, "is not enabled (archo enable") {
		t.Fatalf("move a disabled Mod: exit %d\n%s", code, out)
	}
	ws, local := refOf(t, e, "A", source.Workshop), refOf(t, e, "A", source.Local)
	e.MustRun("swap", local) // the local copy is enabled; one ref picks the Workshop copy
	st, _ := e.App.Loadout()
	if m := st.Ix.ByID[st.List[2].Instance]; m == nil || m.Kind != source.Workshop {
		t.Fatalf("one-ref swap: %+v", st.List[2])
	}
	e.MustRun("swap", local, ws) // the second ref is the enabled one: either order
	st, _ = e.App.Loadout()
	if m := st.Ix.ByID[st.List[2].Instance]; m == nil || m.Kind != source.Local {
		t.Fatalf("either-order swap: %+v", st.List[2])
	}
	if out, code := e.Run("swap", local, b); code == 0 || !strings.Contains(out, "archo lineage merge") {
		t.Fatalf("swap across Lineages: exit %d\n%s", code, out)
	}
}

// 07 §2.1: history lists the newest 10 versions unless --all.
func TestRule07HistoryShowsTenVersions(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	p := mustPlan(t, e)
	for i := 0; i < 11; i++ {
		if _, err := e.App.Store.AddVersion(p, &store.Version{Created: time.Unix(int64(1e9+i), 0), Source: "user", Entries: "[]", Note: fmt.Sprintf("rule07-n%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	out := e.MustRun("history")
	if !strings.Contains(out, "… 2 more (archo history --all)") || strings.Count(out, "rule07-n") != 10 {
		t.Fatalf("history should list 10 of 12 versions:\n%s", out)
	}
	if out := e.MustRun("history", "--all"); strings.Count(out, "rule07-n") != 11 || strings.Contains(out, "more (archo history --all)") {
		t.Fatalf("history --all:\n%s", out)
	}
}

// 07 §3.2: loadout diff takes v<n> or a bare number, and workspace, ws or current for the
// workspace.
func TestRule07DiffVersionAliases(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("disable", "pkg:gone.mod")
	want := e.MustRun("loadout", "diff", "v1", "workspace")
	for _, args := range [][]string{{"1", "ws"}, {"v1", "current"}, {"1", "WS"}} {
		if out := e.MustRun(append([]string{"loadout", "diff"}, args...)...); out != want {
			t.Fatalf("diff %v differs from v1 workspace:\n%s\nwant\n%s", args, out, want)
		}
	}
	if out, code := e.Run("loadout", "diff", "v1", "latest"); code == 0 || !strings.Contains(out, "is not a version") {
		t.Fatalf("unknown alias: exit %d\n%s", code, out)
	}
}

// 07 §2.2: stage restore refuses without refs or --all; with a position it restores one
// Mod only, at that position; a Mod that is no longer loadable is refused.
func TestRule07StageRestoreRules(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.MustRun("scan")
	e.MustRun("enable", refOf(t, e, "B", ""))
	h, a, b := refOf(t, e, "Harmony", ""), refOf(t, e, "A", ""), refOf(t, e, "B", "")
	e.MustRun("stage", "add", a, b)
	if out, code := e.Run("stage", "restore"); code == 0 || !strings.Contains(out, "--all") {
		t.Fatalf("restore without refs: exit %d\n%s", code, out)
	}
	if out, code := e.Run("stage", "restore", "--all", "--at", "1"); code == 0 || !strings.Contains(out, "exactly one staged mod") {
		t.Fatalf("restore two at one position: exit %d\n%s", code, out)
	}
	e.MustRun("stage", "restore", b, "--before", h)
	if got := joined(active(t, e)); got != "Core, B, Harmony, ?gone.mod" {
		t.Fatalf("restore B before Harmony: %s", got)
	}
	// A leaves the disk: it is a tombstone now and cannot go back.
	e.Remove(filepath.Join(e.Workshop, "1001"))
	scanNow(t, e)
	if out, code := e.Run("stage", "restore", a); code == 0 || !strings.Contains(out, "cannot enable") {
		t.Fatalf("restore a removed Mod: exit %d\n%s", code, out)
	}
}

// 07 §7.3: loadout export prints to stdout without --out and never overwrites an
// existing --out file.
func TestRule07ExportOutNeverOverwrites(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	if out := e.MustRun("loadout", "export"); !strings.Contains(out, "brrainz.harmony") {
		t.Fatalf("stdout export:\n%s", out)
	}
	out := filepath.Join(t.TempDir(), "list.txt")
	e.WriteFile(out, "keep me")
	if msg, code := e.Run("loadout", "export", "--out", out); code == 0 || !strings.Contains(msg, "nothing is overwritten") {
		t.Fatalf("export over a file: exit %d\n%s", code, msg)
	}
	if got, _ := os.ReadFile(out); string(got) != "keep me" {
		t.Fatalf("file overwritten: %q", got)
	}
}

// rule07ShareCode builds a share code with prefix around the zlib JSON js.
func rule07ShareCode(prefix, js string) string {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	zw.Write([]byte(js))
	zw.Close()
	return fmt.Sprintf("%s-%08X-%s", prefix, crc32.ChecksumIEEE(buf.Bytes()), base64.RawURLEncoding.EncodeToString(buf.Bytes()))
}

// 07 §7.4: share codes with the RMM1- prefix are read like RC- ones; a share code whose
// version is not 1 is refused.
func TestRule07ShareCodePrefixAndVersion(t *testing.T) {
	t.Parallel()
	l, err := app.ParseList([]byte(rule07ShareCode("RMM1", `[1,"T","1.6",["tester.a"]]`)))
	if err != nil || l.Format != "rimcrow-share" || joined(l.Tokens) != "tester.a" {
		t.Fatalf("RMM1- code: %v %+v", err, l)
	}
	if _, err := app.ParseList([]byte(rule07ShareCode("RC", `[2,"T","1.6",["tester.a"]]`))); err == nil || !strings.Contains(err.Error(), "version 2") {
		t.Fatalf("version 2 accepted: %v", err)
	}
}

// 07 §7.2: a RimArcho list of a newer format is refused; a save is read up to </meta>
// only; JSON entries take packageId/package_id/packageid/id and workshopId/workshop_id/
// publishedFileId, the first duplicate wins; UTF-16 and UTF-8 byte-order marks are read.
func TestRule07ListParsingRules(t *testing.T) {
	t.Parallel()
	if _, err := app.ParseList([]byte(fmt.Sprintf(`{"format":%d,"entries":[]}`, app.PackFormat+1))); err == nil || !strings.Contains(err.Error(), "reads up to") {
		t.Fatalf("newer list format accepted: %v", err)
	}
	save := `<?xml version="1.0" encoding="utf-8"?><savegame><meta><gameVersion>1.6.4633 rev1261</gameVersion>` +
		`<modIds><li>ludeon.rimworld</li><li>tester.a</li></modIds><modNames><li>Core</li><li>A</li></modNames></meta>` +
		`<game><broken<<<`
	if l, err := app.ParseList([]byte(save)); err != nil || joined(l.Tokens) != "ludeon.rimworld, tester.a" || l.Names["tester.a"] != "A" {
		t.Fatalf("save with a damaged body after </meta>: %v %+v", err, l)
	}
	js := `[{"packageId":"a.one","name":"First"},{"package_id":"b.two","workshop_id":"11"},{"packageid":"c.three","publishedFileId":"22"},{"id":"d.four","workshopId":"33"},{"packageId":"A.ONE","name":"Second"}]`
	l, err := app.ParseList([]byte(js))
	if err != nil || joined(l.Tokens) != "a.one, b.two, c.three, d.four" || l.Names["a.one"] != "First" ||
		l.Workshop["b.two"] != "11" || l.Workshop["c.three"] != "22" || l.Workshop["d.four"] != "33" {
		t.Fatalf("JSON key variants: %v %+v", err, l)
	}
	utf16 := []byte{0xFF, 0xFE}
	for _, r := range "tester.a\ntester.b" {
		utf16 = append(utf16, byte(r), 0)
	}
	for name, b := range map[string][]byte{"utf-8 bom": append([]byte("\xEF\xBB\xBF"), "tester.a\ntester.b"...), "utf-16le": utf16} {
		if l, err := app.ParseList(b); err != nil || joined(l.Tokens) != "tester.a, tester.b" {
			t.Fatalf("%s: %v %+v", name, err, l)
		}
	}
}

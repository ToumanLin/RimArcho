package app_test

// Wave-2 guards for 07 and 08 rules that were kept as text (docs/prune/rules/07.tsv,
// 08.tsv): share-code compression, enable refusals, player data across plans and the
// community data's not-modified answer.

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §7.4: an exported share code is zlib-compressed at the highest level.
func TestRule07ShareCodeMaxCompression(t *testing.T) {
	t.Parallel()
	code, err := app.ShareCode("T", "1.6", []string{"ludeon.rimworld", "tester.a", "tester.b"}, map[string]string{"tester.a": "1001"}, map[string]string{"tester.b": "B"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.SplitN(code, "-", 3)[2])
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	js, _ := io.ReadAll(zr)
	var best bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&best, zlib.BestCompression)
	zw.Write(js)
	zw.Close()
	if !bytes.Equal(raw, best.Bytes()) {
		t.Fatal("share code is not compressed with zlib.BestCompression")
	}
}

// 07 §2.3: enable refuses a tombstone (a Mod no longer on disk) and a second copy of a
// packageId in the same location (the game loads only one).
func TestRule07EnableRefusesTombstoneAndSameLocationCopy(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Gone"), testkit.Sample("tester.gone", "Gone"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Twin1"), testkit.Sample("tester.twin", "Twin"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Twin2"), testkit.Sample("tester.twin", "Twin"))
	scanNow(t, e)
	gone := refOf(t, e, "Gone", "")
	e.Remove(filepath.Join(e.Game, "Mods", "Gone"))
	scanNow(t, e)
	if out, code := e.Run("enable", gone); code == 0 || !strings.Contains(out, "tombstone") {
		t.Fatalf("enable a tombstone: exit %d\n%s", code, out)
	}
	refused := 0
	for _, m := range rule07Mods(t, e, "Twin") {
		ix, _ := e.App.Index()
		if out, code := e.Run("enable", ix.Ref(m.ID)); code != 0 && strings.Contains(out, "pkg.duplicate-installed") {
			refused++
		}
	}
	if refused != 1 {
		t.Fatalf("one of two same-location copies should be refused, got %d", refused)
	}
}

// TestRule07BatchEnableLeavesOutWhatItCannot: enabling several Mods at once (select all,
// then enable) enables what a single enable would, one copy per package, and leaves out the
// rest, each named with the single enable's reason: a copy the game ignores beside another
// with its packageId, and a second copy of a package the batch already enables. A single
// enable still refuses; a batch of only refusals is refused with the first reason (07 §2.1,
// §2.3; Linux VM round 2026-12-10: select all over 1,313 Mods refused everything).
func TestRule07BatchEnableLeavesOutWhatItCannot(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Twin1"), testkit.Sample("tester.twin", "Twin"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Twin2"), testkit.Sample("tester.twin", "Twin"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Solo"), testkit.Sample("tester.solo", "Solo"))
	scanNow(t, e)
	ix, _ := e.App.Index()
	var refs []string
	for _, m := range rule07Mods(t, e, "Twin") {
		refs = append(refs, ix.Ref(m.ID))
	}
	solo := refOf(t, e, "Solo", "")
	r, err := e.App.Enable(append(refs, solo), app.Placement{})
	if err != nil {
		t.Fatalf("batch enable: %v", err)
	}
	if len(r.LeftOut) != 1 || !strings.Contains(r.LeftOut[0].Why, "pkg.duplicate-installed") || r.LeftOut[0].Name != "Twin" {
		t.Fatalf("left out: %+v", r.LeftOut)
	}
	st, _ := e.App.Loadout()
	twins := 0
	for _, m := range rule07Mods(t, e, "Twin") {
		if st.List.Index(m.ID) >= 0 {
			twins++
		}
	}
	if twins != 1 || st.List.Index(rule07Mods(t, e, "Solo")[0].ID) < 0 {
		t.Fatalf("enabled twins %d, list %v", twins, st.List)
	}
	if out, code := e.Run("enable", r.LeftOut[0].Ref); code == 0 || !strings.Contains(out, "pkg.duplicate-installed") {
		t.Fatalf("single enable of the ignored copy: exit %d\n%s", code, out)
	}
	if _, err := e.App.Enable([]string{r.LeftOut[0].Ref, r.LeftOut[0].Ref}, app.Placement{}); err == nil || !strings.Contains(err.Error(), "cannot enable") {
		t.Fatalf("a batch of refusals: %v", err)
	}
}

// 07 §1.1: player data belongs to the Lineage, so every plan shows it.
func TestRule07PlayerDataSharedByPlans(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	b := refOf(t, e, "B", "")
	e.MustRun("alias", b, "Bee")
	e.MustRun("tag", "add", b, "rule07tag")
	e.MustRun("plan", "new", "other")
	e.MustRun("plan", "use", "other")
	if p, _ := e.App.CurrentPlan(); p == nil || p.Name != "other" {
		t.Fatalf("current plan: %+v", p)
	}
	m := rule07Mods(t, e, "B")[0]
	if m.Alias != "Bee" || strings.Join(m.Tags, ",") != "rule07tag" {
		t.Fatalf("in plan other: alias %q tags %v", m.Alias, m.Tags)
	}
}

// 08 §2.3: a not-modified (304) answer keeps the stored dataset and advances only its
// check time in the .source.json sidecar, not its download time.
func TestRule08NotModifiedAdvancesOnlyCheckTime(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"r1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"r1"`)
		w.Write([]byte(`{"timestamp":1,"rules":{}}`))
	}))
	t.Cleanup(srv.Close)
	payloads := map[string]string{
		"steamdb":          `{"version":1,"database":{}}`,
		"replacements":     `{"version":"v","rules":[]}`,
		"noversionwarning": `<ModIdsToFix><li>tester.a</li></ModIdsToFix>`,
	}
	for _, d := range app.Datasets {
		url := srv.URL + "/rules.json"
		if d.Key != "rules" {
			url = filepath.Join(e.Root, "sources", d.File)
			e.WriteFile(url, payloads[d.Key])
		}
		e.MustRun("config", "set", "data."+d.Key+".url", url)
	}
	t0 := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	e.App.Now = func() time.Time { return t0 }
	e.MustRun("data", "update", "rules")
	e.App.Now = func() time.Time { return t0.Add(time.Hour) }
	e.MustRun("data", "update", "rules")
	info := e.App.DataStatus()["rules"]
	if info == nil || !info.Checked.Equal(t0.Add(time.Hour)) || !info.Fetched.Equal(t0) {
		t.Fatalf("after 304: %+v", info)
	}
}

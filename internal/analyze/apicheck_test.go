package analyze

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

// apiFixture lays out testdata/dotnet/bin/api (build-api.ps1): a game Managed folder of
// version v (old or new) and the Mods BaseLib, LibMod (its DLL of version v; its Derived
// derives from BaseLib's Base) and ApiMod, in that load order.
func apiFixture(t *testing.T, v string) APIInput {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", "dotnet", "bin", "api")
	dir := t.TempDir()
	cp := func(from, to string) string {
		b, err := os.ReadFile(filepath.Join(src, from))
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, to)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cp(v+"/Assembly-CSharp.dll", "game/Managed/Assembly-CSharp.dll")
	cp(v+"/Facade.dll", "game/Managed/Facade.dll")
	base := cp("base/BaseLib.dll", "mods/base/Assemblies/BaseLib.dll")
	lib := cp(v+"/LibMod.dll", "mods/lib/Assemblies/LibMod.dll")
	mod := cp("mod/ApiMod.dll", "mods/mod/Assemblies/ApiMod.dll")
	return APIInput{Managed: filepath.Join(dir, "game", "Managed"), DLLs: []APIDLL{
		{Instance: "#base", Pkg: "a.base", File: "Assemblies/BaseLib.dll", Path: base},
		{Instance: "#lib", Pkg: "a.lib", File: "Assemblies/LibMod.dll", Path: lib},
		{Instance: "#mod", Pkg: "a.mod", File: "Assemblies/ApiMod.dll", Path: mod},
	}}
}

func apiMissing(rs []*APIResult, inst string) []string {
	var out []string
	for _, r := range rs {
		if r.Instance != inst {
			continue
		}
		for _, m := range r.Missing {
			out = append(out, m.Kind+" "+m.Area+" "+m.Ref)
		}
	}
	sort.Strings(out)
	return out
}

// TestCheckAPI: a Mod built against the old game, run on the new one, is told exactly what
// no longer binds: a removed type, removed and changed members (fields by type, methods by
// parameters), a generic type's member, a nested type's member, another Mod's member. What
// moved to a base class, a type forwarded to another assembly and a soft dependency on a Mod
// that is not loaded are not reported; on the old game nothing is.
func TestCheckAPI(t *testing.T) {
	rs, st := CheckAPI(apiFixture(t, "old"))
	if got := apiMissing(rs, "#mod"); len(got) != 0 || st.Flagged != 0 {
		t.Fatalf("old game: %v", got)
	}
	in := apiFixture(t, "new")
	rs, st = CheckAPI(in)
	want := []string{
		"member game Verse.Holder`1::Gone(!)",
		"member game Verse.Outer+Inner::Old()",
		"member game Verse.Thing::OldMethod()",
		"member mod Lib.Api::Call()",
		"signature game Verse.Thing::Changed(System.Int32)",
		"signature game Verse.Thing::stackCount",
		"type game Verse.OldType",
	}
	got := apiMissing(rs, "#mod")
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("new game:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if st.Checked != 3 || st.Flagged != 1 {
		t.Fatalf("stats %+v", st)
	}
	for _, r := range rs {
		if r.Instance == "#mod" {
			if !strings.Contains(strings.Join(r.NoAssembly, ","), "SoftDep") {
				t.Fatalf("no assembly %v", r.NoAssembly)
			}
			for _, m := range r.Missing {
				if m.Kind != "type" && strings.Join(m.Users, ",") != "ApiMod.Patches.Use" {
					t.Fatalf("users of %s: %v", m.Ref, m.Users)
				}
				if m.Area == "mod" && m.From != "#lib" {
					t.Fatalf("from %q", m.From)
				}
			}
		}
	}
}

type mapAPICache struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (c *mapAPICache) Get(k string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.m[k]
	return b, ok
}

func (c *mapAPICache) Put(k string, b []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[k] = b
}

// TestCheckAPICache: a second check takes every result from the cache, the same; a
// changed provider (LibMod updated to put Call back) makes the DLL that uses it check again.
func TestCheckAPICache(t *testing.T) {
	in := apiFixture(t, "new")
	in.Cache = &mapAPICache{m: map[string][]byte{}}
	first, _ := CheckAPI(in)
	again, st := CheckAPI(in)
	if st.Cached != 3 || strings.Join(apiMissing(first, "#mod"), "|") != strings.Join(apiMissing(again, "#mod"), "|") {
		t.Fatalf("cached %+v: %v vs %v", st, apiMissing(first, "#mod"), apiMissing(again, "#mod"))
	}
	old := apiFixture(t, "old")
	b, _ := os.ReadFile(old.DLLs[1].Path)
	os.WriteFile(in.DLLs[1].Path, b, 0o644)
	rs, st := CheckAPI(in)
	if st.Cached != 1 { // BaseLib uses neither
		t.Fatalf("a changed LibMod: %+v", st)
	}
	for _, m := range apiMissing(rs, "#mod") {
		if strings.Contains(m, "Lib.Api") {
			t.Fatalf("still missing after the update: %s", m)
		}
	}
}

// TestCheckAPIRuntime: a game whose runtimeconfig redirects assembly names and binds members
// leniently (RimWorld 1.7's WaylithClr settings) is checked by those rules: Facade binds to
// Assembly-CSharp by the redirect, a changed parameter or field type of the same arity binds,
// a removed member still does not.
func TestCheckAPIRuntime(t *testing.T) {
	in := apiFixture(t, "new")
	os.Remove(filepath.Join(in.Managed, "Facade.dll"))
	os.WriteFile(filepath.Join(in.Managed, "RimWorld.runtimeconfig.json"), []byte(`{"runtimeOptions":{"configProperties":{
		"WaylithClr.AssemblyNameRedirects":"Fac*=Assembly-CSharp;Other=",
		"WaylithClr.LaxMemberSignatures":true,"WaylithClr.LaxTypeRefResolution":true}}}`), 0o644)
	rt := ReadAPIRuntime(in.Managed)
	if !rt.LaxSignatures || !rt.LaxTypes || rt.Redirect("Facade") != "Assembly-CSharp" || rt.Redirect("Other") != "Other" {
		t.Fatalf("runtime %+v", rt)
	}
	rs, _ := CheckAPI(in)
	want := []string{
		"member game Verse.Holder`1::Gone(!)",
		"member game Verse.Outer+Inner::Old()",
		"member game Verse.Thing::OldMethod()",
		"member mod Lib.Api::Call()",
		"type game Verse.OldType",
	}
	if got := apiMissing(rs, "#mod"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("lax runtime:\n%s", strings.Join(got, "\n"))
	}
	// without the runtimeconfig the same game binds exactly, and Facade is gone
	os.Remove(filepath.Join(in.Managed, "RimWorld.runtimeconfig.json"))
	rs, _ = CheckAPI(in)
	if got := apiMissing(rs, "#mod"); len(got) != 7 {
		t.Fatalf("exact runtime: %v", got)
	}
}

// TestCheckAPIBaseDeps: Lib.Derived::Hello() moved to Derived's base class in another Mod
// (BaseLib); a cached result that bound through that base is checked again when BaseLib
// changes, and BaseLib without Hello() makes it missing.
func TestCheckAPIBaseDeps(t *testing.T) {
	in := apiFixture(t, "new")
	in.Cache = &mapAPICache{m: map[string][]byte{}}
	rs, _ := CheckAPI(in)
	for _, m := range apiMissing(rs, "#mod") {
		if strings.Contains(m, "Hello") {
			t.Fatalf("bound through the base: %s", m)
		}
	}
	nohello, err := os.ReadFile(filepath.Join("..", "..", "testdata", "dotnet", "bin", "api", "base-nohello", "BaseLib.dll"))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(in.DLLs[0].Path, nohello, 0o644)
	rs, st := CheckAPI(in)
	if st.Cached != 0 {
		t.Fatalf("BaseLib changed, still cached: %+v", st)
	}
	if !strings.Contains(strings.Join(apiMissing(rs, "#mod"), "|"), "mod Lib.Derived::Hello()") {
		t.Fatalf("Hello is gone from the base: %v", apiMissing(rs, "#mod"))
	}
}

// TestCheckAPIOrder: copies are matched by assembly name, not file name; a known library
// that is not checked (NoCheck) still provides, and its copy wins when it loads first. An
// older LibMod (under another file name, not checked) loading before the one ApiMod needs
// leaves Lib.Api::Call missing, from the first copy, with Newer naming the Mod whose copy
// has it; loaded the other way round, nothing is missing.
func TestCheckAPIOrder(t *testing.T) {
	in := apiFixture(t, "old") // the game is fine for ApiMod; LibMod old has Call()
	newer := apiFixture(t, "new")
	early := filepath.Join(filepath.Dir(newer.DLLs[1].Path), "Renamed.dll")
	if err := os.Rename(newer.DLLs[1].Path, early); err != nil {
		t.Fatal(err)
	}
	first := APIDLL{Instance: "#early", Pkg: "a.early", File: "Assemblies/Renamed.dll", Path: early, NoCheck: true}
	in.DLLs = append([]APIDLL{first}, in.DLLs...)
	rs, st := CheckAPI(in)
	var hit *APIMissing
	for _, r := range rs {
		if r.Instance == "#early" {
			t.Fatalf("a NoCheck DLL was checked")
		}
		for i, m := range r.Missing {
			if r.Instance == "#mod" && m.Ref == "Lib.Api::Call()" {
				hit = &r.Missing[i]
			}
		}
	}
	if hit == nil || hit.From != "#early" || hit.Newer != "#lib" || hit.Area != "mod" {
		t.Fatalf("order case: %+v (%v)", hit, apiMissing(rs, "#mod"))
	}
	if st.DLLs != 3 { // BaseLib, the first LibMod, ApiMod: #lib's copy is not loaded
		t.Fatalf("stats %+v", st)
	}
	fs := apiFindings([]*Mod{{Instance: "#early"}, {Instance: "#base"}, {Instance: "#lib"}, {Instance: "#mod"}}, rs, "1.6", nil)
	if len(fs) != 1 || fs[0].Code != "dll.api-order" || strings.Join(fs[0].Subjects, ",") != "@{#mod},@{#early},@{#lib}" || fs[0].Confidence != "likely" {
		t.Fatalf("findings %+v", fs)
	}
	if fs := apiFindings(nil, rs, "1.7", nil); fs[0].Confidence != "possible" {
		t.Fatalf("1.7: %s", fs[0].Confidence)
	}
	// 05 §4.3 dll.built-in-mod: when the Mod whose older copy loads first is one the game has
	// built in, the advice is disabling it, not the order
	if fs := apiFindings(nil, rs, "1.7", map[string]bool{"#early": true}); len(fs) != 1 || fs[0].Code != "dll.built-in-mod" ||
		strings.Join(fs[0].Subjects, ",") != "@{#early},@{#mod}" || strings.Join(fs[0].Suggestions, ",") != "archo disable @{#early}" ||
		!strings.Contains(fs[0].Claim, "has @{#early} built in") {
		t.Fatalf("built-in: %+v", fs)
	}
	// the newer copy first: nothing missing
	in.DLLs[0], in.DLLs[2] = in.DLLs[2], in.DLLs[0]
	rs, _ = CheckAPI(in)
	if got := apiMissing(rs, "#mod"); len(got) != 0 {
		t.Fatalf("newer copy first: %v", got)
	}
}

// A check with the Harmony fact cache passes each DLL's sum to the missing game API check,
// which then reads no DLL only to hash it again (#34); the results are those of a check
// that hashes every DLL itself.
func TestCheckAPISumsFromHarmonyLayer(t *testing.T) {
	in := apiFixture(t, "new")
	var mods []*Mod
	for i, d := range in.DLLs {
		dir := filepath.Dir(filepath.Dir(d.Path))
		mods = append(mods, &Mod{Instance: d.Instance, Pkg: d.Pkg, Name: d.Pkg, Pos: i + 1, Dir: dir, SnapHash: []byte(d.Pkg)})
	}
	reads := 0
	var mu sync.Mutex
	old := readAPISum
	readAPISum = func(p string) ([]byte, error) { mu.Lock(); reads++; mu.Unlock(); return old(p) }
	t.Cleanup(func() { readAPISum = old })
	check := func(asms AssemblyCache) ([]string, int) {
		t.Helper()
		reads = 0
		out, err := Run(Input{Mods: mods, MM: "1.6", Managed: in.Managed, APIs: &mapAPICache{m: map[string][]byte{}}, Assemblies: asms})
		if err != nil {
			t.Fatal(err)
		}
		var fs []string
		for _, f := range out.Findings {
			if strings.HasPrefix(f.Code, "dll.") {
				fs = append(fs, f.Code+" "+f.Claim)
			}
		}
		sort.Strings(fs)
		return fs, reads
	}
	want, n := check(nil)
	if n != 3 || len(want) == 0 {
		t.Fatalf("without a Harmony cache: %d DLLs hashed by the API check, findings %v", n, want)
	}
	got, n := check(&memCache{m: map[string][]byte{}})
	if n != 0 {
		t.Errorf("with the Harmony cache the API check read %d DLLs, want 0", n)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("findings differ:\n%v\nwant\n%v", got, want)
	}
}

// TestRule05BuiltInMods (05 §4.3 dll.built-in-mod): a Mod is built into the game when the
// runtime redirects its own assemblies and all it has left are known libraries it bundles
// (1.7: Prepatcher and its 0Harmony); a Mod with code of its own is not.
func TestRule05BuiltInMods(t *testing.T) {
	rt := APIRuntime{Redirects: [][2]string{{"0PrepatcherAPI", "RimWorldWaylith.PrepatcherCompat"}, {"PrepatcherImpl", "RimWorldWaylith.PrepatcherCompat"}, {"UnityEngine*", "UnityStubs"}}}
	as := []*AssemblyFacts{
		{Instance: "#pre", File: "Assemblies/0Harmony.dll", Skipped: true},
		{Instance: "#pre", File: "Assemblies/0PrepatcherAPI.dll", Skipped: true},
		{Instance: "#pre", File: "Assemblies/PrepatcherImpl.dll"},
		{Instance: "#own", File: "Assemblies/PrepatcherImpl.dll"},
		{Instance: "#own", File: "Assemblies/Own.dll"},
		{Instance: "#lib", File: "Assemblies/0Harmony.dll", Skipped: true},
		{Instance: "#off", File: "Assemblies/PrepatcherImpl.dll"},
	}
	dirs := map[string]string{"#pre": "a", "#own": "b", "#lib": "c"}
	got := builtInMods(as, dirs, rt)
	if !got["#pre"] || got["#own"] || got["#lib"] || got["#off"] || len(got) != 1 {
		t.Fatalf("built in: %v", got)
	}
}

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
// version v (old or new) and the Mods ApiMod and LibMod (LibMod's DLL of version v).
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
	lib := cp(v+"/LibMod.dll", "mods/lib/Assemblies/LibMod.dll")
	mod := cp("mod/ApiMod.dll", "mods/mod/Assemblies/ApiMod.dll")
	return APIInput{Managed: filepath.Join(dir, "game", "Managed"), DLLs: []APIDLL{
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
	if st.Checked != 2 || st.Flagged != 1 {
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
	if st.Cached != 2 || strings.Join(apiMissing(first, "#mod"), "|") != strings.Join(apiMissing(again, "#mod"), "|") {
		t.Fatalf("cached %+v: %v vs %v", st, apiMissing(first, "#mod"), apiMissing(again, "#mod"))
	}
	old := apiFixture(t, "old")
	b, _ := os.ReadFile(old.DLLs[0].Path)
	os.WriteFile(in.DLLs[0].Path, b, 0o644)
	rs, st := CheckAPI(in)
	if st.Cached != 0 {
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

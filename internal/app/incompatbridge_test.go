package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A declared incompatibility that a third enabled Mod names on both sides is made
// compatible by it (issue #45, 05 §4.3): incompat.bridged, info, with the bridge as a
// subject and in the evidence. Without such a Mod, or with it disabled, nothing changes.
func TestIncompatBridge(t *testing.T) {
	t.Parallel()
	dep := func(p string) string {
		return "<li><packageId>" + p + "</packageId><displayName>" + p + "</displayName></li>"
	}
	cases := []struct {
		name    string
		bridge  string // About.xml elements of tester.bridge; "" for no bridge Mod
		enabled bool   // the bridge is in the list
		bridged bool
		fields  string // the bridge's evidence line
	}{
		{"dependencies", "<modDependencies>" + dep("tester.a") + dep("tester.b") + "</modDependencies>", true, true,
			"About.xml modDependencies: tester.a, tester.b"},
		{"loadAfter", "<loadAfter><li>tester.a</li><li>Tester.B</li></loadAfter>", true, true,
			"About.xml loadAfter: tester.a, tester.b"},
		{"mixed", "<modDependencies>" + dep("tester.a") + "</modDependencies><loadAfter><li>tester.b</li></loadAfter>", true, true,
			"About.xml modDependencies: tester.a; loadAfter: tester.b"},
		{"forceLoadAfter", "<forceLoadAfter><li>tester.a</li><li>tester.b</li></forceLoadAfter>", true, true,
			"About.xml loadAfter: tester.a, tester.b"},
		{"this version", "<loadAfterByVersion><v1.6><li>tester.a</li><li>tester.b</li></v1.6></loadAfterByVersion>", true, true,
			"About.xml loadAfter: tester.a, tester.b"},
		{"dependencies this version", "<modDependenciesByVersion><v1.6>" + dep("tester.a") + dep("tester.b") + "</v1.6></modDependenciesByVersion>", true, true,
			"About.xml modDependencies: tester.a, tester.b"},
		{"another version", "<loadAfterByVersion><v1.5><li>tester.a</li><li>tester.b</li></v1.5></loadAfterByVersion>", true, false, ""},
		{"one side", "<modDependencies>" + dep("tester.a") + "</modDependencies>", true, false, ""},
		{"loadBefore", "<loadBefore><li>tester.a</li><li>tester.b</li></loadBefore>", true, false, ""},
		{"disabled", "<modDependencies>" + dep("tester.a") + dep("tester.b") + "</modDependencies>", false, false, ""},
		{"none", "", false, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := setup(t, false)
			e.WriteMod(filepath.Join(e.Game, "Mods", "A"), testkit.Mod{PackageID: "tester.a", Name: "Gene A"})
			e.WriteFile(filepath.Join(e.Game, "Mods", "B", "About", "About.xml"), `<ModMetaData><packageId>tester.b</packageId><name>Gene B</name>
<supportedVersions><li>1.6</li></supportedVersions><incompatibleWith><li>tester.a</li></incompatibleWith></ModMetaData>`)
			list := []string{"ludeon.rimworld", "tester.a", "tester.b"}
			if c.bridge != "" {
				e.WriteFile(filepath.Join(e.Game, "Mods", "Bridge", "About", "About.xml"), `<ModMetaData><packageId>tester.bridge</packageId><name>Gene Patch</name>
<supportedVersions><li>1.6</li></supportedVersions>`+c.bridge+`</ModMetaData>`)
				if c.enabled {
					list = append(list, "tester.bridge")
				}
			}
			e.WriteModsConfig("1.6.4633 rev1261", list...)
			scanNow(t, e)
			st, err := e.App.Loadout()
			if err != nil {
				t.Fatal(err)
			}
			fs, err := e.App.DeclFindings(st)
			if err != nil {
				t.Fatal(err)
			}
			var active, bridged []*finding.Finding
			for _, f := range fs {
				switch f.Code {
				case "incompat.active":
					active = append(active, f)
				case "incompat.bridged":
					bridged = append(bridged, f)
				}
			}
			if !c.bridged {
				if len(active) != 1 || len(bridged) != 0 || active[0].Severity != finding.Error {
					t.Fatalf("want incompat.active only: %+v %+v", active, bridged)
				}
				return
			}
			if len(active) != 0 || len(bridged) != 1 {
				t.Fatalf("want incompat.bridged only: %+v %+v", active, bridged)
			}
			f := bridged[0]
			br, _ := st.Ix.ResolveOne("pkg:tester.bridge")
			if f.Severity != finding.Info || len(f.Subjects) != 3 || f.Subjects[2] != finding.Inst(br.ID) {
				t.Fatalf("finding %+v", f)
			}
			if !strings.Contains(f.Claim, finding.Inst(br.ID)+" names both") {
				t.Fatalf("claim %q", f.Claim)
			}
			if last := f.Evidence[len(f.Evidence)-1]; last.Ref != finding.Inst(br.ID) || last.Text != c.fields {
				t.Fatalf("evidence %+v", f.Evidence)
			}
			// archo why names the bridge
			if out := e.MustRun("why", "pkg:tester.a", "pkg:tester.b"); !strings.Contains(out, "makes them work together") || !strings.Contains(out, st.Ix.Ref(br.ID)+" makes them work together") {
				t.Fatalf("why:\n%s", out)
			}
		})
	}
}

// A bridge the game does not load (here a listed Workshop Mod unsubscribed since, residue)
// bridges nothing: the pair stays an error and the launch asks about it again. A loaded one
// is named once by archo why.
func TestIncompatBridgeLoadable(t *testing.T) {
	t.Parallel()
	about := func(e *testkit.Env, id, pkg, body string) {
		e.AddWorkshop(id, testkit.Mod{PackageID: pkg, Name: pkg, Files: map[string]string{"About/About.xml": "<ModMetaData><packageId>" + pkg +
			"</packageId><name>" + pkg + "</name><supportedVersions><li>1.6</li></supportedVersions>" + body + "</ModMetaData>"}})
	}
	for _, residue := range []bool{false, true} {
		e := setup(t, false)
		about(e, "1001", "tester.a", "")
		about(e, "1002", "tester.b", "<incompatibleWith><li>tester.a</li></incompatibleWith>")
		about(e, "1003", "tester.bridge", "<loadAfter><li>tester.a</li><li>tester.b</li></loadAfter>")
		e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a", "tester.b", "tester.bridge")
		scanNow(t, e)
		if residue { // still listed, now residue (mod.unloadable)
			e.Unsubscribe("1003")
			scanNow(t, e)
			if len(byCode(problems(t, e).List, "mod.unloadable")) != 1 {
				t.Fatal("the bridge is not unloadable")
			}
		}
		ps := problems(t, e)
		active, bridged := byCode(ps.List, "incompat.active"), byCode(ps.List, "incompat.bridged")
		asked := false
		for _, w := range app.LaunchWarningsOf(ps) {
			asked = asked || w.Check.Code == "incompat.active"
		}
		out := e.MustRun("why", "pkg:tester.a", "pkg:tester.b")
		n := strings.Count(out, "makes them work together")
		if residue {
			if len(active) != 1 || len(bridged) != 0 || !asked || n != 0 {
				t.Fatalf("residue bridge: active %d bridged %d asked %v why:\n%s", len(active), len(bridged), asked, out)
			}
			continue
		}
		if len(active) != 0 || len(bridged) != 1 || asked || n != 1 {
			t.Fatalf("bridge: active %d bridged %d asked %v why:\n%s", len(active), len(bridged), asked, out)
		}
	}
}

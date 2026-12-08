package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
)

// 12 §4.4 Rename: the rename itself never replaces a destination that exists (one that
// appeared after the name check), and a rename of the same file that changes only the case
// works.
func TestRule12RenameNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "Old.rws"), filepath.Join(dir, "New.rws")
	for p, s := range map[string]string{from: "save", to: "appeared meanwhile"} {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := renameNoReplace(from, to); !errors.Is(err, os.ErrExist) {
		t.Fatalf("rename onto an existing file: %v", err)
	}
	if b, _ := os.ReadFile(to); string(b) != "appeared meanwhile" {
		t.Fatalf("destination replaced: %q", b)
	}
	if err := renameNoReplace(from, filepath.Join(dir, "OLD.rws")); err != nil {
		t.Fatalf("case-only rename: %v", err)
	}
}

// 12 §4.4 "Automatic copy at launch": App.Close waits for an automatic save copy still
// running.
func TestRule12CloseWaitsForLaunchCopy(t *testing.T) {
	a, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.launchCopies.Add(1) // a copy startLaunchCopy started
	closed := make(chan error, 1)
	go func() { closed <- a.Close() }()
	select {
	case <-closed:
		t.Fatal("Close returned while a copy ran")
	case <-time.After(50 * time.Millisecond):
	}
	a.launchCopies.Done()
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
}

// rule12Thing is a ThingDef fact of copy "m".
func rule12Thing(defName, name, parent string, abstract bool, fields ...analyze.DefField) analyze.DefFact {
	d := analyze.DefFact{Instance: "m", Type: "ThingDef", DefName: defName, Name: name, Parent: parent, Abstract: abstract}
	if len(fields) > 0 {
		d.Content = &analyze.DefContent{Version: analyze.DefContentVersion, Fields: fields}
	}
	return d
}

// rule12NaturalRock is building/isNaturalRock true.
var rule12NaturalRock = analyze.DefField{Name: "building", Children: []analyze.DefField{{Name: "isNaturalRock", Value: "True"}}}

// 12 §1.4: a compressed-thing hash no ThingDef has is tried as a compressible Def pushed up to
// three places past its own hash, when exactly one fits; compressible is natural rock (own
// or inherited, ore included) and what derives from ChunkBase or ChunkRockBase.
func TestRule12CompressedThingHashes(t *testing.T) {
	all := []analyze.DefFact{
		rule12Thing("", "RockBase", "", true, rule12NaturalRock),
		rule12Thing("Granite", "", "RockBase", false), // inherits natural rock
		rule12Thing("", "ChunkRockBase", "", true),
		rule12Thing("ChunkGranite", "", "ChunkRockBase", false),
		rule12Thing("", "ChunkBase", "", true),
		rule12Thing("ChunkSlag", "", "ChunkBase", false),
		rule12Thing("Steel", "", "", false), // not compressible
	}
	tg := &gridThings{all: all, byName: map[string]*analyze.DefFact{}}
	for i := range tg.all {
		if d := &tg.all[i]; d.Name != "" {
			tg.byName[d.Name] = d
		}
	}
	active := func(string) bool { return true }
	run := func(cells map[uint16]int) *gridResult {
		g := &gridResult{refs: map[string]map[string]int{}, left: map[string]int{}, may: map[string]map[string]bool{}}
		g.thingRefs(cells, tg, active)
		return g
	}
	h := defShortHash
	for _, c := range []struct {
		name   string
		hash   uint16
		want   string // "" left unnamed
		reason string
	}{
		{"Granite", h("Granite") + 3, "Granite", "three places on"},
		{"Granite", h("Granite") + 4, "", "four places on"},
		{"ChunkGranite", h("ChunkGranite") + 1, "ChunkGranite", "a ChunkRockBase chunk"},
		{"ChunkSlag", h("ChunkSlag") + 2, "ChunkSlag", "a ChunkBase chunk"},
		{"Steel", h("Steel") + 1, "", "not compressible"},
	} {
		g := run(map[uint16]int{c.hash: 7})
		if got := g.refs["ThingDef"][c.name]; c.want != "" && got != 7 {
			t.Errorf("%s (%s): refs %v, left %v", c.name, c.reason, g.refs, g.left)
		} else if c.want == "" && (len(g.refs["ThingDef"]) != 0 || g.left["ThingDef"] != 1) {
			t.Errorf("%s (%s) named: refs %v", c.name, c.reason, g.refs)
		}
	}
	// Two compressible Defs with the same own hash fit: neither is chosen.
	twin := append([]analyze.DefFact{}, all...)
	var other string
	for i := 0; other == ""; i++ {
		if n := fmt.Sprintf("Rock%d", i); h(n) == h("Granite") && n != "Granite" {
			other = n
		}
	}
	twin = append(twin, rule12Thing(other, "", "RockBase", false))
	tg.all = twin
	if g := run(map[uint16]int{h("Granite") + 2: 1}); len(g.refs["ThingDef"]) != 0 || g.left["ThingDef"] != 1 {
		t.Errorf("two candidates: refs %v", g.refs)
	}
}

// rule12Node is a resolver node with content fields at the current version.
func rule12Node(name, parent string, fields ...analyze.DefField) *contentNode {
	return &contentNode{fact: analyze.DefFact{Type: "ThingDef", DefName: name, Name: name, Parent: parent,
		Content: &analyze.DefContent{Version: analyze.DefContentVersion, Fields: fields}}}
}

func rule12Resolver(nodes ...*contentNode) *contentResolver {
	r := &contentResolver{defs: map[string][]*contentNode{}, parents: map[string][]*contentNode{}, memo: map[*contentNode]contentResolution{}, visiting: map[*contentNode]bool{}, active: func(string) bool { return true }}
	for _, n := range nodes {
		r.parents[n.fact.Name] = append(r.parents[n.fact.Name], n)
	}
	return r
}

// 12 §2.2: inheritance is followed at most 64 levels deep (deeper is unclassified), and a
// null block (IsNull) clears what the parent set; content fields of another version do not
// classify.
func TestRule12InheritanceDepthAndNull(t *testing.T) {
	chain := func(n int) (*contentResolver, *contentNode) {
		nodes := []*contentNode{rule12Node("P0", "", analyze.DefField{Name: "category", Value: "Item"})}
		for i := 1; i < n; i++ {
			nodes = append(nodes, rule12Node(fmt.Sprintf("P%d", i), fmt.Sprintf("P%d", i-1)))
		}
		return rule12Resolver(nodes...), nodes[n-1]
	}
	if r, leaf := chain(64); func() bool { f, ok := r.resolve(leaf, 0); return !ok || value(f, "category") != "Item" }() {
		t.Error("a 64-level chain did not resolve")
	}
	if r, leaf := chain(65); func() bool { _, ok := r.resolve(leaf, 0); return ok }() {
		t.Error("a 65-level chain resolved")
	}
	parent := rule12Node("Weapon", "", analyze.DefField{Name: "tools", Children: []analyze.DefField{{Name: "li"}}}, analyze.DefField{Name: "category", Value: "Item"})
	child := rule12Node("Unarmed", "Weapon", analyze.DefField{Name: "tools", Null: true})
	f, ok := rule12Resolver(parent, child).resolve(child, 0)
	if _, has := f["tools"]; !ok || has || value(f, "category") != "Item" {
		t.Errorf("null block: ok %v, fields %v", ok, f)
	}
	old := rule12Node("Old", "", analyze.DefField{Name: "category", Value: "Item"})
	old.fact.Content.Version = analyze.DefContentVersion + 1
	r := rule12Resolver(old)
	f, ok = r.resolve(old, 0)
	if key, _, classified := r.category(old, f, ok); ok || classified || key != "other" {
		t.Errorf("content of another version: ok %v, %s classified %v", ok, key, classified)
	}
}

// 12 §2.2 race predicates: with Anomaly active, an entity (flesh EntityFlesh,
// EntityMechanical or Fleshbeast) is a creature, never an animal, even when its flesh is
// organic.
func TestRule12AnomalyEntityIsCreature(t *testing.T) {
	race := analyze.DefField{Name: "race", Children: []analyze.DefField{{Name: "intelligence", Value: "Animal"}, {Name: "fleshType", Value: "EntityFlesh"}}}
	beast := rule12Node("Revenant", "", race)
	flesh := &contentNode{fact: analyze.DefFact{Type: "FleshTypeDef", DefName: "EntityFlesh",
		Content: &analyze.DefContent{Version: analyze.DefContentVersion}}} // isOrganic defaults true
	r := rule12Resolver(beast)
	r.defs["EntityFlesh"] = []*contentNode{flesh}
	f, ok := r.resolve(beast, 0)
	if key, _, classified := r.category(beast, f, ok); key != "creatures" || !classified {
		t.Fatalf("an entity with Anomaly: %s classified %v", key, classified)
	}
}

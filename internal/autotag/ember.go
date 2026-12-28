package autotag

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"os"
	"strings"
	"sync"
)

// Ember's tags (07 §6.1; research docs/research/2026-12-12_llm-mod-tags.md §9): a table of
// Workshop IDs and the vocabulary ids (sub-tags or top-level ids) of each Mod's main topic and
// important parts (Ember's weights 3 and 2), at most MaxTags, most certain first. An LLM (Meta's Muse Ember 1.1) read every Workshop
// Mod's title, description, Workshop tags and required items once, and GPT-6.3 Astra those
// added since (scripts/autotags/weekly.py; a line without ids: its page does not say what it
// does); the table ships with
// RimArcho, and a newer one may be put in the home's cache (EmberFile).

// Sub is a sub-tag: a narrower topic under the vocabulary id Parent.
type Sub struct{ ID, Name, Parent string }

// EmberFile is the name of a newer table in the home's cache folder, read instead of the
// bundled one when present (one line per Mod: "<Workshop ID>:<id>,<id>").
const EmberFile = "ember-tags.txt"

//go:embed ember.txt.gz
var emberBundled []byte

// Table is Ember's tags by Workshop ID.
type Table map[string][]string

var parent = map[string]string{}

func init() {
	for _, s := range Subs {
		Names[s.ID] = s.Name
		parent[s.ID] = s.Parent
	}
}

// Parent is the id a sub-tag sits under ("" for a top-level id).
func Parent(id string) string { return parent[id] }

// Top is id's top-level id: its parent, or id itself.
func Top(id string) string {
	if p := parent[id]; p != "" {
		return p
	}
	return id
}

// Under: id is top or a sub-tag of top.
func Under(id, top string) bool { return id == top || parent[id] == top }

// SubsOf are top's sub-tags in the order shown.
func SubsOf(top string) []Sub {
	var out []Sub
	for _, s := range Subs {
		if s.Parent == top {
			out = append(out, s)
		}
	}
	return out
}

// Listed are the ids that can be suggested, in the vocabulary's order, each top-level id
// followed by its sub-tags: the ids rules may suggest, those with sub-tags, and every id of
// the bundled table.
func Listed() []string { return listed() }

var listed = sync.OnceValue(func() []string {
	var out []string
	uses := bundled().Uses()
	for _, id := range IDs {
		subs := SubsOf(id)
		if !Suggested(id) && len(subs) == 0 && !uses[id] {
			continue
		}
		out = append(out, id)
		for _, s := range subs {
			out = append(out, s.ID)
		}
	}
	return out
})

var tables sync.Map // path → Table

// EmberTable is the table at path when it can be read, else the bundled one; read once per
// path (a new table is read at the next start).
func EmberTable(path string) Table {
	if t, ok := tables.Load(path); ok {
		return t.(Table)
	}
	var t Table
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			t = ParseTable(bytes.NewReader(b))
		}
	}
	if len(t) == 0 {
		t = bundled()
	}
	tables.Store(path, t)
	return t
}

var bundled = sync.OnceValue(func() Table {
	z, err := gzip.NewReader(bytes.NewReader(emberBundled))
	if err != nil {
		return Table{}
	}
	return ParseTable(z)
})

// ParseTable reads a table: one "<Workshop ID>:<id>,<id>" a line. Ids not in the vocabulary
// are skipped (a newer table may know sub-tags this RimArcho does not), and so are lines that
// are not of that form.
func ParseTable(r io.Reader) Table {
	t := Table{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		ws, ids, ok := strings.Cut(strings.TrimSpace(sc.Text()), ":")
		if !ok || ws == "" || strings.Trim(ws, "0123456789") != "" {
			continue
		}
		var keep []string
		for _, id := range strings.Split(ids, ",") {
			if id = strings.TrimSpace(id); Valid(id) && len(keep) < MaxTags {
				keep = append(keep, id)
			}
		}
		if len(keep) > 0 {
			t[ws] = keep
		}
	}
	return t
}

// Uses are the ids the table suggests for at least one Mod.
func (t Table) Uses() map[string]bool {
	out := map[string]bool{}
	for _, ids := range t {
		for _, id := range ids {
			out[id] = true
		}
	}
	return out
}

// Suggest is the suggestions of the Mod with Workshop ID ws (nil when the table has none):
// its main topic and important parts, most certain first.
func (t Table) Suggest(ws string) []Suggestion {
	ids := t[ws]
	if len(ids) == 0 {
		return nil
	}
	out := make([]Suggestion, 0, len(ids))
	for i, id := range ids {
		out = append(out, Suggestion{ID: id, Score: float64(len(ids) - i), Why: Why{From: "ember"}})
	}
	return out
}

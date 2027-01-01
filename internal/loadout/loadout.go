// Package loadout models the ordered mod list (07 §1.1–§3): entries, the game's registry of
// loadable instances with its packageId tokens (`_steam`), resolution of ModsConfig.xml
// entries, and diffs between lists.
package loadout

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// Entry is one position of a Loadout: an Instance, or an entry that matched nothing
// (kept, never silently dropped — 07 §4.2).
type Entry struct {
	Instance   string `json:"i,omitempty"`
	Missing    string `json:"m,omitempty"`    // the token as found in ModsConfig.xml
	Name       string `json:"name,omitempty"` // source metadata retained for unresolved imports
	WorkshopID string `json:"ws,omitempty"`
	Lineage    string `json:"l,omitempty"`
}

// Key identifies an entry within a list.
func (e Entry) Key() string {
	if e.Instance != "" {
		return e.Instance
	}
	return "missing:" + e.Missing
}

// List is an ordered Loadout.
type List []Entry

// Encode serialises a list for storage.
func (l List) Encode() string {
	if l == nil {
		l = List{}
	}
	b, _ := json.Marshal(l)
	return string(b)
}

// Decode parses a stored list.
func Decode(s string) List {
	var l List
	json.Unmarshal([]byte(s), &l)
	return l
}

// Index returns the position of an instance, or -1.
func (l List) Index(id string) int {
	for i, e := range l {
		if e.Instance == id {
			return i
		}
	}
	return -1
}

// Equal compares two lists.
func (l List) Equal(o List) bool {
	if len(l) != len(o) {
		return false
	}
	for i := range l {
		if l[i] != o[i] {
			return false
		}
	}
	return true
}

// IndexKey is the place of the entry with a key (Entry.Key), or -1.
func (l List) IndexKey(key string) int {
	for i, e := range l {
		if e.Key() == key {
			return i
		}
	}
	return -1
}

// Clone copies a list.
func (l List) Clone() List { return append(List(nil), l...) }

// Candidate is an Instance the game would register: live, not residue, not unloadable,
// and reachable from Data/, Mods/ or the subscribed workshop (directly or via an alias).
type Candidate struct {
	ID        string
	PackageID string      // lower case
	Kind      source.Kind // official, local or workshop: the game-visible location
	Folder    string      // folder name at that location
	Lineage   string
}

// Registry mirrors ModLister.RebuildModList + TryAddMod (17 §6 item 5): official, then
// Mods/, then workshop, each in folder order. A workshop copy of a packageId already taken
// by a non-workshop copy is registered as <pkg>_steam; any other duplicate is rejected.
type Registry struct {
	byToken  map[string]*Candidate
	byFolder map[string]*Candidate
	token    map[string]string // instance → token
	byID     map[string]*Candidate
	Rejected []*Candidate // duplicates the game refuses to register (pkg.duplicate-installed)
	byPkg    map[string][]*Candidate
	given    []Candidate // the candidates as passed, in their order
}

// Given returns the candidates the registry was built from, in the order passed. A
// Registry is never changed after NewRegistry, so sessions may share one; the slice is
// clipped, so appending to it copies.
func (r *Registry) Given() []Candidate { return slices.Clip(r.given) }

func kindRank(k source.Kind) int {
	switch k {
	case source.Official:
		return 0
	case source.Local:
		return 1
	default:
		return 2
	}
}

// FolderBefore is the order Windows gives a folder's entries in, and so the game's: by the
// capital letters, where "_" comes after every letter.
func FolderBefore(a, b string) bool {
	if x, y := strings.ToUpper(a), strings.ToUpper(b); x != y {
		return x < y
	}
	return a < b
}

// NewRegistry registers candidates in game order. It keeps cands for Given: the caller
// must not change them afterwards.
func NewRegistry(cands []Candidate) *Registry {
	cs := append([]Candidate(nil), cands...)
	sort.SliceStable(cs, func(i, j int) bool {
		if a, b := kindRank(cs[i].Kind), kindRank(cs[j].Kind); a != b {
			return a < b
		}
		return FolderBefore(cs[i].Folder, cs[j].Folder)
	})
	r := &Registry{byToken: map[string]*Candidate{}, byFolder: map[string]*Candidate{}, token: map[string]string{},
		byID: map[string]*Candidate{}, byPkg: map[string][]*Candidate{}, given: slices.Clip(cands)}
	for i := range cs {
		c := &cs[i]
		r.byID[c.ID] = c
		r.byPkg[c.PackageID] = append(r.byPkg[c.PackageID], c)
		tok := c.PackageID
		if prev, dup := r.byToken[tok]; dup {
			if c.Kind == source.Workshop && prev.Kind != source.Workshop {
				tok += "_steam"
			}
			if _, dup2 := r.byToken[tok]; dup2 {
				r.Rejected = append(r.Rejected, c)
				continue
			}
		}
		r.byToken[tok] = c
		r.token[c.ID] = tok
		if _, ok := r.byFolder[strings.ToLower(c.Folder)]; !ok {
			r.byFolder[strings.ToLower(c.Folder)] = c
		}
	}
	return r
}

// Loadable reports whether the game registers this instance.
func (r *Registry) Loadable(id string) bool { _, ok := r.token[id]; return ok }

// Winner is the instance the game registers under id's packageId when id itself is
// rejected as a duplicate ("" when id is registered or unknown).
func (r *Registry) Winner(id string) string {
	c := r.byID[id]
	if c == nil || r.Loadable(id) {
		return ""
	}
	for _, tok := range []string{c.PackageID, c.PackageID + "_steam"} {
		if w := r.byToken[tok]; w != nil && w.ID != id && w.Kind == c.Kind {
			return w.ID
		}
	}
	if w := r.byToken[c.PackageID]; w != nil && w.ID != id {
		return w.ID
	}
	return ""
}

// Known reports whether id is a candidate at all (possibly rejected as a duplicate).
func (r *Registry) Known(id string) bool { _, ok := r.byID[id]; return ok }

// Token is the ModsConfig.xml identifier of a registered instance ("" if not registered).
func (r *Registry) Token(id string) string { return r.token[id] }

// Folder is the folder name the game sees a candidate under ("" if it is none).
func (r *Registry) Folder(id string) string {
	if c := r.byID[id]; c != nil {
		return c.Folder
	}
	return ""
}

// SamePackage returns the other candidates declaring id's packageId.
func (r *Registry) SamePackage(id string) []*Candidate {
	c := r.byID[id]
	if c == nil {
		return nil
	}
	var out []*Candidate
	for _, o := range r.byPkg[c.PackageID] {
		if o.ID != id {
			out = append(out, o)
		}
	}
	return out
}

// Resolution explains how one ModsConfig.xml token was resolved.
type Resolution struct {
	Token    string
	Instance string // "" when missing
	Via      string // "id", "folder", "steam-suffix", "missing", "duplicate", "other-copy"
}

// Resolve maps one token per 07 §4.2: full id, then folder name, then id without _steam.
func (r *Registry) Resolve(token string) Resolution {
	t := strings.ToLower(strings.TrimSpace(token))
	if c := r.byToken[t]; c != nil {
		return Resolution{Token: token, Instance: c.ID, Via: "id"}
	}
	if c := r.byFolder[t]; c != nil && r.Loadable(c.ID) {
		return Resolution{Token: token, Instance: c.ID, Via: "folder"}
	}
	if base, ok := strings.CutSuffix(t, "_steam"); ok {
		if c := r.byToken[base]; c != nil {
			return Resolution{Token: token, Instance: c.ID, Via: "steam-suffix"}
		}
	}
	return Resolution{Token: token, Via: "missing"}
}

// FromTokens resolves activeMods into a list. An instance enabled twice keeps only its
// first position (the game deactivates the later one). Of two copies of one Mod the one the
// game loads stays (OneCopy); the other's token is "other-copy".
func (r *Registry) FromTokens(tokens []string) (List, []Resolution) {
	var l List
	var res []Resolution
	seen := map[string]bool{}
	for _, t := range tokens {
		x := r.Resolve(t)
		switch {
		case x.Instance == "":
			l = append(l, Entry{Missing: strings.ToLower(strings.TrimSpace(t))})
		case seen[x.Instance]:
			x.Via = "duplicate"
		default:
			seen[x.Instance] = true
			l = append(l, Entry{Instance: x.Instance})
		}
		res = append(res, x)
	}
	l, left := r.OneCopy(l)
	for _, e := range left {
		for i := range res {
			if e.Instance != "" && res[i].Instance == e.Instance && res[i].Via != "duplicate" {
				res[i].Via = "other-copy"
			}
		}
	}
	return l, res
}

// OneCopy leaves out of l the copies of a Mod the game does not load beside another: with a
// packageId and its "_steam" both enabled, ModsConfig disables the one registered later, the
// Workshop's, wherever it stands in the list (1.6.4871 and 1.7.5041 alike). left are the
// entries left out.
func (r *Registry) OneCopy(l List) (one, left List) {
	plain := map[string]bool{}
	for _, e := range l {
		if t := r.copyToken(e); t != "" && !strings.HasSuffix(t, "_steam") {
			plain[t] = true
		}
	}
	for i, e := range l {
		base, second := strings.CutSuffix(r.copyToken(e), "_steam")
		if second && plain[base] {
			if left == nil {
				one = l[:i:i]
			}
			left = append(left, e)
		} else if left != nil {
			one = append(one, e)
		}
	}
	if left == nil {
		return l, nil
	}
	return one, left
}

// copyToken is the name e has in ModsConfig.xml ("" for a copy the game does not register).
func (r *Registry) copyToken(e Entry) string {
	if e.Instance != "" {
		return r.token[e.Instance]
	}
	return e.Missing
}

// Tokens renders a list as activeMods identifiers. Missing entries are written back as
// they were, and an instance the game cannot register right now (deleted, disabled) is
// written as fallback(id) — its packageId — so the list survives a mod being absent.
func (r *Registry) Tokens(l List, fallback func(id string) string) []string {
	out := make([]string, 0, len(l))
	for _, e := range l {
		if e.Instance != "" {
			t := r.Token(e.Instance)
			if t == "" && fallback != nil {
				t = fallback(e.Instance)
			}
			if t != "" {
				out = append(out, t)
			}
			continue
		}
		out = append(out, e.Missing)
	}
	return out
}

// Heal resolves missing entries that now match an instance (installed or scanned since),
// unless that instance is already in the list.
func (r *Registry) Heal(l List) List {
	out := l
	copied := false
	for i, e := range l {
		if e.Missing == "" {
			continue
		}
		id := r.Resolve(e.Missing).Instance
		if id == "" || out.Index(id) >= 0 {
			continue
		}
		if !copied {
			out, copied = l.Clone(), true
		}
		out[i] = Entry{Instance: id}
	}
	return out
}

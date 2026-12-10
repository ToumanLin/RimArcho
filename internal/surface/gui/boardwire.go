//go:build windows || cgo

package gui

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
	"sync"
	"weak"

	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The board as the page receives it (16 §2.5, 18 §2 "List switch"): every live Mod's row
// is in the Mod table, which the page keeps and is sent again only as the rows that
// changed (ModTable); the board names rows by their place in that table. The enabled and
// staging columns are the places in order plus the few rows the table cannot hold (an
// entry with no installed Mod, a Mod no longer live) and the list's marks; Not enabled is
// the table minus both, ordered in the page (lists.js disabledOrder) by the rules of
// view.sortDisabled, checked against Dis. A list switch was 1.2–1.9 MB of rows the page
// already had.

// tableRow is one Mod's row in the table: its display data, with its Disabled order keys.
type tableRow struct {
	view.Item
	T   int64 `json:"t,omitempty"`   // its own time in the Disabled order (view.disabledTime)
	Off int   `json:"off,omitempty"` // Core and the DLCs: 1 + release order (order.OfficialRank)
}

// inlineRow is a column's row the table does not hold, with its name's rank.
type inlineRow struct {
	view.Item
	NR int `json:"nr"`
}

// BoardWire is a board's columns as the page reads them.
type BoardWire struct {
	Table     string `json:"table"`               // the Mod table's stamp the places refer to
	On        []any  `json:"on"`                  // Enabled: a table place, or an inlineRow
	OnPos     []int  `json:"onPos,omitempty"`     // load positions, when not 1, 2, 3…
	OnUnsaved []int  `json:"onUnsaved,omitempty"` // indexes into On changed since the save
	OnUnder   []int  `json:"onUnder,omitempty"`   // indexes into On of packs under their original
	Stage     []any  `json:"stage"`               // Staging: as On
	Dis       uint32 `json:"dis"`                 // FNV-1a of Not enabled's ids, joined by "\n"
	DisN      int    `json:"disN"`                // its rows
}

// modTable is one version of the Mod table, kept so a later one can be sent as a change.
type modTable struct {
	stamp  string
	env    string // the Game Config's ID
	order  []string
	rows   [][]byte // JSON of each row, in order
	at     map[string]int
	nr, cr []int
	names  []string // the distinct lower-case names, sorted (the ranks of inline rows)
}

// ModTableReply is the table, whole or as the rows changed since Base.
type ModTableReply struct {
	Stamp string                     `json:"stamp"`
	Base  string                     `json:"base,omitempty"`  // "" for the whole table
	Order []string                   `json:"order,omitempty"` // every row's id; nil: Base's
	Rows  map[string]json.RawMessage `json:"rows"`
	// NR, CR: in Order, each row's place among the library's distinct lower-case names and
	// copy labels, in Go's byte order (the page compares these, not the text).
	NR []int `json:"nr"`
	CR []int `json:"cr"`
}

// tables keeps the last boards' wire forms and the tables they refer to. Boards are built
// on page readers (an API of their own), so it is the package's, not one window's.
var tables = struct {
	sync.Mutex
	byBoard []boardEntry
	byStamp []*modTable
}{}

// boardEntry is a board's wire form. The board itself is not kept: Not enabled's ids are,
// for DisabledOrder (a test keeps the whole board, keepBoards).
type boardEntry struct {
	b   weak.Pointer[view.Board]
	w   *BoardWire
	dis []string
	all *view.Board
}

// keptTables: the tables kept per Game Config (a scan, a tag… make the next one; the page
// asks for the one its board names moments later); keptBoards: the boards' wire forms.
const keptTables, keptBoards = 4, 32

// keepBoards, set by tests, keeps each entry's board, whose columns restoreCols gives back
// to boards decoded from events.
var keepBoards bool

// wireOf is b's wire form, made once per board.
func wireOf(b *view.Board) *BoardWire {
	if b == nil {
		return nil
	}
	tables.Lock()
	for _, e := range tables.byBoard {
		if e.b.Value() == b {
			tables.Unlock()
			return e.w
		}
	}
	tables.Unlock()
	t := tableOf(b)
	w := wireBoard(b, t)
	tables.Lock()
	defer tables.Unlock()
	// a table used again is the newest: the page diffs the next one against it, so it must
	// not be the first of its Game Config's to go
	if at := slices.IndexFunc(tables.byStamp, func(x *modTable) bool { return x.stamp == t.stamp }); at >= 0 {
		x := tables.byStamp[at]
		tables.byStamp = append(slices.Delete(tables.byStamp, at, at+1), x)
	} else {
		if b.St != nil && b.St.Ix != nil {
			t.env = b.St.Ix.Env.ID
		}
		tables.byStamp = append(tables.byStamp, t)
		// the oldest of this Game Config's when it has more than keptTables
		n := 0
		for _, x := range tables.byStamp {
			if x.env == t.env {
				n++
			}
		}
		if n > keptTables {
			at := slices.IndexFunc(tables.byStamp, func(x *modTable) bool { return x.env == t.env })
			tables.byStamp = slices.Delete(tables.byStamp, at, at+1)
		}
		if len(tables.byStamp) > 4*keptBoards {
			tables.byStamp = tables.byStamp[1:]
		}
	}
	e := boardEntry{b: weak.Make(b), w: w, dis: disabledIDs(b)}
	if keepBoards {
		e.all = b
	}
	tables.byBoard = append(tables.byBoard, e)
	if len(tables.byBoard) > keptBoards {
		tables.byBoard = tables.byBoard[1:]
	}
	return w
}

func tableOf(b *view.Board) *modTable {
	t := &modTable{order: make([]string, len(b.Lib)), rows: make([][]byte, len(b.Lib)), at: make(map[string]int, len(b.Lib))}
	h := fnv.New64a()
	lower := make([]string, len(b.Lib))
	labels := make([]string, len(b.Lib))
	// the rows' JSON, a part each on up to 8 goroutines (5,300 rows: 12 ms on one)
	parts := min(8, len(b.Lib)/256+1)
	var wg sync.WaitGroup
	for p := range parts {
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			for i := lo; i < hi; i++ {
				it := &b.Lib[i]
				row := tableRow{Item: *it, T: it.SortTime}
				if r := order.OfficialRank(it.Package); r <= len(order.Official) {
					row.Off = r + 1
				}
				t.rows[i], _ = json.Marshal(row)
			}
		}(p*len(b.Lib)/parts, (p+1)*len(b.Lib)/parts)
	}
	wg.Wait()
	for i, it := range b.Lib {
		t.order[i], t.at[it.ID] = it.ID, i
		h.Write([]byte(it.ID))
		h.Write(t.rows[i])
		lower[i], labels[i] = it.Lower, it.CopyLabel
	}
	t.names, t.nr = ranks(lower)
	_, t.cr = ranks(labels)
	for _, r := range [][]int{t.nr, t.cr} {
		for _, v := range r {
			fmt.Fprint(h, v, ",")
		}
	}
	t.stamp = fmt.Sprintf("%x", h.Sum64())
	return t
}

// ranks is each value's place among the distinct values sorted bytewise, as 2, 4, 6…:
// a value outside them ranks odd, between its neighbours (nameRank).
func ranks(vs []string) ([]string, []int) {
	d := slices.Clone(vs)
	slices.Sort(d)
	d = slices.Compact(d)
	out := make([]int, len(vs))
	for i, v := range vs {
		j, _ := slices.BinarySearch(d, v)
		out[i] = 2*j + 2
	}
	return d, out
}

// nameRank is lower's rank among t's names (ranks).
func (t *modTable) nameRank(lower string) int {
	j, found := slices.BinarySearch(t.names, lower)
	if found {
		return 2*j + 2
	}
	return 2*j + 1
}

func wireBoard(b *view.Board, t *modTable) *BoardWire {
	w := &BoardWire{Table: t.stamp, On: []any{}, Stage: []any{}}
	place := func(it view.Item) any {
		if i, ok := t.at[it.ID]; ok && !it.Missing {
			return i
		}
		return inlineRow{Item: it, NR: t.nameRank(it.Lower)}
	}
	regular := true
	for i, it := range b.Cols[view.Active] {
		w.On = append(w.On, place(it))
		if it.Unsaved {
			w.OnUnsaved = append(w.OnUnsaved, i)
		}
		if it.Pack != nil && it.Pack.Under {
			w.OnUnder = append(w.OnUnder, i)
		}
		if it.Pos != i+1 {
			regular = false
		}
	}
	if !regular {
		for _, it := range b.Cols[view.Active] {
			w.OnPos = append(w.OnPos, it.Pos)
		}
	}
	for _, it := range b.Cols[view.Staging] {
		w.Stage = append(w.Stage, place(it))
	}
	ids := disabledIDs(b)
	h := fnv.New32a()
	h.Write([]byte(strings.Join(ids, "\n")))
	w.Dis, w.DisN = h.Sum32(), len(ids)
	return w
}

// tableReply is the table want, as the rows changed since have when that version is
// still kept; nil when want is not kept (the page reads the workspace again).
func tableReply(have, want string) *ModTableReply {
	tables.Lock()
	defer tables.Unlock()
	var base, t *modTable
	for _, x := range tables.byStamp {
		if x.stamp == want {
			t = x
		}
		if x.stamp == have {
			base = x
		}
	}
	if t == nil {
		return nil
	}
	out := &ModTableReply{Stamp: t.stamp, Rows: map[string]json.RawMessage{}, NR: t.nr, CR: t.cr}
	if base != nil && base != t {
		out.Base = base.stamp
		if !slices.Equal(base.order, t.order) {
			out.Order = t.order
		}
		for i, id := range t.order {
			if j, ok := base.at[id]; !ok || string(base.rows[j]) != string(t.rows[i]) {
				out.Rows[id] = t.rows[i]
			}
		}
		return out
	}
	out.Order = t.order
	for i, id := range t.order {
		out.Rows[id] = t.rows[i]
	}
	return out
}

// ModTable is the Mod table with stamp want (the board's table), as the rows changed
// since the page's have ("" when it has none). nil when want is no longer kept: the page
// reads the workspace again.
func (s *API) ModTable(have, want string) *ModTableReply {
	return tableReply(have, want)
}

// DisabledOrder is Not enabled's ids in the board's order, for a page whose own order did
// not match the board's (Dis): the board's order wins. nil when that board is no longer
// kept (the page reads the workspace again).
func (s *API) DisabledOrder(table string, dis uint32) []string {
	tables.Lock()
	defer tables.Unlock()
	for _, e := range tables.byBoard {
		if e.w.Table == table && e.w.Dis == dis {
			return e.dis
		}
	}
	return nil
}

func disabledIDs(b *view.Board) []string {
	ids := make([]string, len(b.Cols[view.Inactive]))
	for i, it := range b.Cols[view.Inactive] {
		ids[i] = it.ID
	}
	return ids
}

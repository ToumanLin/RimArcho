package xdoc

import "sort"

// Index answers, for the children of one element (the merged document's Defs root), which
// of them carry a given defName child or Name attribute and which have a given element
// name, in document order. It is kept current as the document changes: a change costs the
// work of the Defs it touches, never a pass over the whole root (05 §5.2).
//
// The mutating methods of Doc call touch before they change anything. A change that can
// alter a Def's keys takes the Def out of the key maps at once (while its old keys can
// still be read) and queues it; the next query puts the queued Defs back with their new
// keys, order and type.
type Index struct {
	d    *Doc
	root int32

	nameID, defNameID int32

	built     bool
	byDefName map[string][]int32
	byName    map[string][]int32
	// ord: document-order key of every indexed child of root. Keys leave gaps, so a node
	// inserted between two others takes a key between theirs; when a gap is used up, all
	// keys are assigned again.
	ord map[int32]int64
	// byType: the root's element children by element name, each list in document order.
	byType map[int32][]int32

	queued  map[int32]struct{}
	pending []int32

	// names: for a child of root, a set of bits (name id mod 256) holding the bit of every
	// element name in its subtree, itself included; built on first use, dropped when
	// anything below the child changes (MayHold)
	names map[int32]*nameSet
	// values: the same for the string values (XPath string()) of every element and text
	// node in the subtree, as 1,024 bits of their hashes (MayHoldText)
	values map[int32]*valueSet

	gen uint64

	// Builds counts whole passes over the root's children; Hits counts keyed lookups.
	Builds, Hits int
}

const ordGap = 1 << 20

// EnableIndex starts an index over the children of root and returns it. The first query
// builds it.
func (d *Doc) EnableIndex(root int32) *Index {
	d.ix = &Index{d: d, root: root, nameID: d.names.ID("Name"), defNameID: d.names.ID("defName")}
	return d.ix
}

// Gen changes with every change to the document's tree, attributes or text.
func (ix *Index) Gen() uint64 { return ix.gen }

// Root is the element whose children are indexed.
func (ix *Index) Root() int32 { return ix.root }

// touch is called before p's child list changes by n (attached or detached), before n's
// attribute attr changes (attr ≥ 0; p is n's parent), and before the text of text node n
// under p changes.
func (ix *Index) touch(p, n, attr int32) {
	ix.gen++
	if !ix.built || p == None {
		return
	}
	d := ix.d
	if attr < 0 {
		if p == ix.root {
			delete(ix.names, n)
			delete(ix.values, n)
		}
	}
	if attr >= 0 {
		if p == ix.root && attr == ix.nameID {
			ix.unkey(n)
		}
		return
	}
	if p == ix.root {
		if d.at(n).parent == ix.root { // leaving
			ix.unkey(n)
			ix.dropOrder(n)
		} else { // arriving: not keyed yet
			ix.queue(n)
		}
		return
	}
	// inside a Def: its keys change only through a defName child
	below, top := n, p
	for {
		pp := d.at(top).parent
		if pp == ix.root {
			break
		}
		if pp == None {
			return
		}
		below, top = top, pp
	}
	delete(ix.names, top)
	delete(ix.values, top)
	if bn := d.at(below); bn.kind == KindElement && bn.name == ix.defNameID {
		ix.unkey(top)
	}
}

func (ix *Index) queue(n int32) bool {
	if _, ok := ix.queued[n]; ok {
		return false
	}
	ix.queued[n] = struct{}{}
	ix.pending = append(ix.pending, n)
	return true
}

// unkey removes Def t from the key maps, by the keys it has now, and queues it.
func (ix *Index) unkey(t int32) {
	if !ix.queue(t) {
		return // already out
	}
	d := ix.d
	if d.at(t).kind != KindElement {
		return
	}
	for _, a := range d.Attrs(t) {
		if a.Name == ix.nameID {
			ix.byName[a.Value] = without(ix.byName[a.Value], t)
		}
	}
	for c := d.at(t).first; c != None; c = d.at(c).next {
		if cn := d.at(c); cn.kind == KindElement && cn.name == ix.defNameID {
			k := d.InnerText(c)
			ix.byDefName[k] = without(ix.byDefName[k], t)
		}
	}
}

func without(l []int32, t int32) []int32 {
	for i, x := range l {
		if x == t {
			return append(l[:i:i], l[i+1:]...)
		}
	}
	return l
}

// dropOrder forgets a child that leaves the root.
func (ix *Index) dropOrder(n int32) {
	o, ok := ix.ord[n]
	if !ok {
		return
	}
	delete(ix.ord, n)
	if d := ix.d; d.at(n).kind == KindElement {
		id := d.at(n).name
		l := ix.byType[id]
		i := sort.Search(len(l), func(i int) bool { return ix.ord[l[i]] >= o || l[i] == n })
		// n's key is gone from ord, so the search stops at n itself or at the first later node
		for i < len(l) && l[i] != n {
			i++
		}
		if i < len(l) {
			ix.byType[id] = append(l[:i], l[i+1:]...)
		}
	}
}

func (ix *Index) build() {
	ix.Builds++
	d := ix.d
	ix.byDefName = make(map[string][]int32, 40000)
	ix.byName = make(map[string][]int32, 8000)
	ix.ord = make(map[int32]int64, 40000)
	ix.byType = map[int32][]int32{}
	ix.queued = map[int32]struct{}{}
	ix.pending = ix.pending[:0]
	ix.names = map[int32]*nameSet{}
	var o int64
	for t := d.at(ix.root).first; t != None; t = d.at(t).next {
		o += ordGap
		ix.ord[t] = o
		if tn := d.at(t); tn.kind == KindElement {
			ix.byType[tn.name] = append(ix.byType[tn.name], t)
			ix.key(t)
		}
	}
	ix.built = true
}

// key adds Def t to the key maps.
func (ix *Index) key(t int32) {
	d := ix.d
	for _, a := range d.Attrs(t) {
		if a.Name == ix.nameID {
			ix.byName[a.Value] = append(ix.byName[a.Value], t)
		}
	}
	for c := d.at(t).first; c != None; c = d.at(c).next {
		if cn := d.at(c); cn.kind == KindElement && cn.name == ix.defNameID {
			k := d.InnerText(c)
			// two defName children of one text: one entry
			if l := ix.byDefName[k]; len(l) == 0 || l[len(l)-1] != t {
				ix.byDefName[k] = append(l, t)
			}
		}
	}
}

// sync brings the index up to date with the document.
func (ix *Index) sync() {
	if !ix.built {
		ix.build()
		return
	}
	if len(ix.pending) == 0 {
		return
	}
	d := ix.d
	for _, n := range ix.pending {
		delete(ix.queued, n)
		if d.at(n).parent != ix.root {
			continue
		}
		if _, ok := ix.ord[n]; !ok {
			if !ix.place(n) {
				ix.build() // the gap is used up: number everything again
				return
			}
			if nn := d.at(n); nn.kind == KindElement {
				ix.insertType(nn.name, n)
			}
		}
		if d.at(n).kind == KindElement {
			ix.key(n)
		}
	}
	ix.pending = ix.pending[:0]
}

// place gives the new child n an order key between its neighbours'; false when there is
// no room.
func (ix *Index) place(n int32) bool {
	d := ix.d
	// the run of unplaced siblings around n takes evenly spaced keys between the placed
	// neighbours
	first := n
	var lo int64
	for {
		p := d.at(first).prev
		if p == None {
			break
		}
		if o, ok := ix.ord[p]; ok {
			lo = o
			break
		}
		first = p
	}
	count := int64(0)
	hi := int64(-1)
	for c := first; c != None; c = d.at(c).next {
		if o, ok := ix.ord[c]; ok {
			hi = o
			break
		}
		count++
	}
	step := int64(ordGap)
	if hi >= 0 {
		if step = (hi - lo) / (count + 1); step < 1 {
			return false
		}
	}
	o := lo
	for c := first; count > 0; c, count = d.at(c).next, count-1 {
		o += step
		ix.ord[c] = o
		if c != n {
			// a sibling that is still queued: it gets its type entry here and its keys
			// when its turn comes
			if cn := d.at(c); cn.kind == KindElement {
				ix.insertType(cn.name, c)
			}
		}
	}
	return true
}

func (ix *Index) insertType(id, n int32) {
	l := ix.byType[id]
	o := ix.ord[n]
	if len(l) == 0 || ix.ord[l[len(l)-1]] < o {
		ix.byType[id] = append(l, n)
		return
	}
	i := sort.Search(len(l), func(i int) bool { return ix.ord[l[i]] > o })
	l = append(l, 0)
	copy(l[i+1:], l[i:])
	l[i] = n
	ix.byType[id] = l
}

// ByDefName returns the root's children with a defName child whose text is v, unordered
// (shared; do not modify).
func (ix *Index) ByDefName(v string) []int32 {
	ix.sync()
	return ix.byDefName[v]
}

// ByName returns the root's children whose Name attribute is v, unordered (shared).
func (ix *Index) ByName(v string) []int32 {
	ix.sync()
	return ix.byName[v]
}

// OfType returns the root's element children named by id, in document order (shared).
// MayHold reports whether the subtree of t, a child of the root, may hold an element named
// id; false means it holds none (#34: a `//ResearchProjectDef[…]` walked all 5.5 million
// nodes of a large list, 0.1–0.2 s for each such patch operation, to find nodes that are
// below a few Defs).
func (ix *Index) MayHold(t, id int32) bool {
	if !ix.built {
		ix.build() // from here on touch keeps the sets current
	}
	set := ix.names[t]
	if set == nil {
		set = &nameSet{}
		ix.addNames(set, t)
		ix.names[t] = set
	}
	return set.has(id)
}

// nameSet: 256 bits, a name id's bit at id mod 256 (64 bits left most bits of a large
// Def's set on, so few Defs were passed over)
// MayHoldText reports whether the subtree of t, a child of the root, may hold an element
// or text node whose string value hashes to one of hs (TextHash); false means none does
// (#34: `//li[.="…"]` read the text of every li of a large list, 0.12–0.22 s for each such
// patch operation, the slowest operations of the slowest 1.7 list).
func (ix *Index) MayHoldText(t int32, hs []uint64) bool {
	if !ix.built {
		ix.build()
	}
	set := ix.values[t]
	if set == nil {
		set = &valueSet{}
		ix.addValues(set, t)
		if ix.values == nil {
			ix.values = map[int32]*valueSet{}
		}
		ix.values[t] = set
	}
	for _, h := range hs {
		if set.has(h) {
			return true
		}
	}
	return false
}

// valueSet: 1,024 bits, two per string value (from two parts of its hash)
type valueSet [16]uint64

func (s *valueSet) add(h uint64) {
	a, b := h&1023, h>>32&1023
	s[a>>6] |= 1 << (a & 63)
	s[b>>6] |= 1 << (b & 63)
}

func (s *valueSet) has(h uint64) bool {
	a, b := h&1023, h>>32&1023
	return s[a>>6]&(1<<(a&63)) != 0 && s[b>>6]&(1<<(b&63)) != 0
}

// A string's hash, polynomial mod 2^64, so that a parent's value (its text nodes' texts
// one after the other) hashes from its children's: hash(ab) = hash(a)·B^len(b) + hash(b).
const textHashBase = 1099511628211

// TextHash is the hash MayHoldText takes for the string value s.
func TextHash(s string) uint64 {
	var h uint64
	for i := 0; i < len(s); i++ {
		h = h*textHashBase + uint64(s[i]) + 1
	}
	return h
}

// addValues adds the string value of t and of every node below it to set, and returns t's
// value's hash and B^len.
func (ix *Index) addValues(set *valueSet, t int32) (h, pow uint64) {
	d := ix.d
	if d.at(t).kind == KindText {
		s := d.Text(t)
		h, pow = 0, 1
		for i := 0; i < len(s); i++ {
			h = h*textHashBase + uint64(s[i]) + 1
			pow *= textHashBase
		}
		set.add(h)
		return h, pow
	}
	h, pow = 0, 1
	for c := d.at(t).first; c != None; c = d.at(c).next {
		ch, cp := ix.addValues(set, c)
		h, pow = h*cp+ch, pow*cp
	}
	set.add(h)
	return h, pow
}

type nameSet [4]uint64

func (s *nameSet) add(id int32)      { s[uint32(id)>>6&3] |= 1 << (uint32(id) & 63) }
func (s *nameSet) has(id int32) bool { return s[uint32(id)>>6&3]&(1<<(uint32(id)&63)) != 0 }

func (ix *Index) addNames(set *nameSet, t int32) {
	d := ix.d
	if tn := d.at(t); tn.kind == KindElement {
		set.add(tn.name)
	}
	for c := d.at(t).first; c != None; c = d.at(c).next {
		if d.at(c).kind == KindElement {
			ix.addNames(set, c)
		}
	}
}

func (ix *Index) OfType(id int32) []int32 {
	ix.sync()
	return ix.byType[id]
}

// Sort puts children of the root in document order.
func (ix *Index) Sort(l []int32) {
	if len(l) < 2 {
		return
	}
	ix.sync()
	if len(l) == 2 {
		if ix.ord[l[0]] > ix.ord[l[1]] {
			l[0], l[1] = l[1], l[0]
		}
		return
	}
	sort.Slice(l, func(i, j int) bool { return ix.ord[l[i]] < ix.ord[l[j]] })
}

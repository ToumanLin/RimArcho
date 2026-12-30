package app

import (
	"fmt"
	"hash/maphash"
	"slices"
	"sort"
	"strconv"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// attrMemo keeps the attribution of a growing log's clusters between reads (06 §5 "A growing
// log"): a cluster is attributed again only when something attribution reads of it changed —
// its first sample, count, phases, lines and neighbours, or what the companion log says about
// it — or when the inputs of the whole log changed (the analysis, the list, the patch failures,
// the companion file). A rule that reads lines after the first sample beyond the neighbours
// (assemblyRules) leaves its cluster out.
type attrMemo struct {
	base string // the analysis inputs (logInputKey) and the companion's path
	key  string // the whole log's inputs
	hits int    // clusters taken from the memo (tests)
	// clusters keeps each distinct entry's class and key and each message's normalised form.
	clusters logs.ClusterMemo
	by       map[string]memoCluster
}

type memoCluster struct {
	sum uint64
	lc  *LogCluster // after attributeCluster, referrers and textureProviders
}

var memoSeed = maphash.MakeSeed()

// begin starts a read with the whole log's inputs; a change forgets every cluster.
func (m *attrMemo) begin(key string) {
	if m.key != key || m.by == nil {
		m.key, m.by = key, map[string]memoCluster{}
	}
}

// get is the kept attribution of a cluster whose inputs sum to sum, copied.
func (m *attrMemo) get(key string, sum uint64) *LogCluster {
	if c, ok := m.by[key]; ok && c.sum == sum {
		m.hits++
		return c.lc.clone()
	}
	return nil
}

func (m *attrMemo) put(key string, sum uint64, lc *LogCluster) {
	m.by[key] = memoCluster{sum, lc.clone()}
}

// keep drops the clusters a read no longer has (a hint re-keyed them).
func (m *attrMemo) keep(keys map[string]bool) {
	for k := range m.by {
		if !keys[k] {
			delete(m.by, k)
		}
	}
}

// clone copies what attribution and the report's last steps change.
func (lc *LogCluster) clone() *LogCluster {
	c := *lc
	cl := *lc.Cluster
	cl.Lines = slices.Clone(cl.Lines)
	cl.Phases = slices.Clone(cl.Phases)
	c.Cluster = &cl
	c.Attr = slices.Clone(lc.Attr) // nil stays nil (JSON null)
	for i, a := range lc.Attr {
		x := *a
		x.Evidence = slices.Clone(a.Evidence)
		c.Attr[i] = &x
	}
	c.Next = slices.Clone(lc.Next)
	c.Checklist = slices.Clone(lc.Checklist)
	c.Details = slices.Clone(lc.Details)
	c.Near = slices.Clone(lc.Near)
	c.Trace = slices.Clone(lc.Trace)
	c.missingTypes = slices.Clone(lc.missingTypes)
	c.offTypes = slices.Clone(lc.offTypes)
	return &c
}

// clusterSum sums what attributeCluster reads of a cluster: the cluster as clustering made it,
// its first sample, its neighbours and its companion entry.
func clusterSum(c *logs.Cluster, near []string, ce *logs.CompanionEntry) uint64 {
	var h maphash.Hash
	h.SetSeed(memoSeed)
	s := func(v string) {
		h.WriteString(strconv.Itoa(len(v)))
		h.WriteByte(':')
		h.WriteString(v)
	}
	n := func(v int) { s(strconv.Itoa(v)) }
	b := func(v bool) {
		if v {
			h.WriteByte('t')
		} else {
			h.WriteByte('f')
		}
	}
	phase := func(p *logs.Phase) {
		if p == nil {
			s("-")
			return
		}
		s(p.Name)
		s(p.Save)
		n(p.Index)
		n(p.Line)
		s(p.At.String())
	}
	s(c.ID)
	s(c.Key)
	s(c.Template)
	s(c.Class)
	n(c.Count)
	phase(c.Phase)
	for _, pc := range c.Phases {
		phase(pc.Phase)
		n(pc.Count)
	}
	h.WriteByte('|')
	for _, l := range c.Lines {
		n(l)
	}
	h.WriteByte('|')
	if e := c.First; e != nil {
		phase(e.Phase)
		n(e.Line)
		s(e.Message)
		s(e.Ref)
		b(e.Dup)
		s(e.Level)
		for _, x := range e.Extra {
			s(x)
		}
		h.WriteByte('|')
		for _, fr := range e.Frames {
			s(fr.Text)
			s(fr.Type)
			s(fr.Method)
			b(fr.Patched)
			b(fr.Caller)
			b(fr.HasIL)
			n(fr.IL)
			for _, p := range fr.Harmony {
				s(p.Kind)
				s(p.Owner)
				s(p.PatchType)
				s(p.PatchMethod)
				s(p.Text)
			}
			h.WriteByte('/')
		}
	}
	h.WriteByte('|')
	for _, x := range near {
		s(x)
	}
	h.WriteByte('|')
	if ce != nil {
		s(ce.Key)
		s(ce.Level)
		s(ce.At.String())
		n(ce.Count)
		phase(ce.Phase)
		for _, pc := range ce.Phases {
			phase(pc.Phase)
			n(pc.Count)
		}
		s(ce.Def)
		s(ce.Inferred)
		for _, l := range [][]string{ce.Files, ce.Mods, ce.Refs} {
			for _, x := range l {
				s(x)
			}
			h.WriteByte('/')
		}
		roles := make([]string, 0, len(ce.Roles))
		for k, v := range ce.Roles {
			roles = append(roles, k+"="+v)
		}
		sort.Strings(roles)
		for _, x := range roles {
			s(x)
		}
	}
	return h.Sum64()
}

// memoInputs is what attribution reads of the whole log besides its clusters: the phases, the
// patch failures, the companion file and the unanalysed mods.
func memoInputs(lf *logs.File, comp *logs.Companion, fails []analyze.LogFailure, unanalysed int, gameVersion, as string) string {
	var h maphash.Hash
	h.SetSeed(memoSeed)
	for _, f := range fails {
		h.WriteString(f.Mod + "\x00" + f.Desc + "\x00" + f.File + "\x01")
	}
	c := "-"
	if comp != nil {
		c = fmt.Sprintf("%s|%s|%t|%t", comp.Path, comp.Session, comp.Monitor, comp.HasPhases)
	}
	return fmt.Sprintf("%x|%t|%t|%s|%d|%s|%s|%s", h.Sum64(), lf.HasPhases, lf.Waylith, lf.Version, unanalysed, gameVersion, as, c)
}

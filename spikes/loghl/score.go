package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// gold is one line of tasks.jsonl, the fields scored here.
type gold struct {
	ID       string `json:"id"`
	Tier     int    `json:"tier"`
	Class    string `json:"class"`
	Split    string `json:"split"`
	Gist     string `json:"gist"`
	Template string `json:"template"`
	Answer   struct {
		Verdict string `json:"verdict"`
		Causes  []struct {
			Pkg  string `json:"pkg"`
			Role string `json:"role"`
		} `json:"causes"`
		CauseType  string `json:"cause_type"`
		UnknownWhy string `json:"unknown_why"`
		Confidence string `json:"confidence"`
	} `json:"answer"`
}

func (g *gold) sources() map[string]bool {
	out := map[string]bool{}
	if g.Answer.Verdict == "cause" {
		for _, x := range g.Answer.Causes {
			if x.Role == "source" {
				out[strings.ToLower(x.Pkg)] = true
			}
		}
	}
	return out
}

func readGold(c *config) (map[string]*gold, error) {
	held, err := os.ReadFile(c.Held)
	if err != nil {
		return nil, err
	}
	isHeld := map[string]bool{}
	for _, id := range strings.Fields(string(held)) {
		isHeld[id] = true
	}
	f, err := os.Open(c.Gold)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]*gold{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		var g gold
		if err := json.Unmarshal(sc.Bytes(), &g); err != nil {
			return nil, err
		}
		if isHeld[g.ID] != (g.Split == "heldout") {
			return nil, fmt.Errorf("%s: heldout.txt and tasks.jsonl disagree", g.ID)
		}
		out[g.ID] = &g
	}
	return out, sc.Err()
}

type splitFile struct {
	Seed   uint64   `json:"seed"`
	Tune   []string `json:"tune"`
	Select []string `json:"select"`
}

func (c *config) ids(set string) ([]string, error) {
	var s splitFile
	switch set {
	case "tune", "select", "dev":
		if err := readJSON(filepath.Join(c.Root, "split.json"), &s); err != nil {
			return nil, err
		}
		return map[string][]string{"tune": s.Tune, "select": s.Select, "dev": append(slices.Clone(s.Tune), s.Select...)}[set], nil
	case "heldout":
		b, err := os.ReadFile(c.Held)
		return strings.Fields(string(b)), err
	case "extra":
		b, err := os.ReadFile(c.Extra)
		if err != nil {
			return nil, err
		}
		var out []string
		for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			var it item
			if err := json.Unmarshal([]byte(l), &it); err != nil {
				return nil, err
			}
			out = append(out, it.ID)
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown set %q", set)
}

// split links dev items that share a template, a log or a source Mod, and draws whole groups
// into select until each class holds 30% of its items there: of 20,000 seeded orders, the
// first with the smallest deviation.
func split(c *config, seed uint64) error {
	path := filepath.Join(c.Root, "split.json")
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s exists: the split is fixed", path)
	}
	all, err := readGold(c)
	if err != nil {
		return err
	}
	parent := map[string]string{}
	var find func(string) string
	find = func(x string) string {
		if p, ok := parent[x]; ok && p != x {
			r := find(p)
			parent[x] = r
			return r
		}
		parent[x] = x
		return x
	}
	var ids []string
	total := map[string]int{}
	for id, g := range all {
		if g.Split != "dev" {
			continue
		}
		ids = append(ids, id)
		total[g.Class]++
	}
	sort.Strings(ids)
	for _, id := range ids {
		g := all[id]
		keys := []string{"t " + g.Template, "g " + g.Gist}
		for m := range g.sources() {
			keys = append(keys, "m "+m)
		}
		sort.Strings(keys)
		for _, k := range keys {
			parent[find("i "+id)] = find(k)
		}
	}
	groups := map[string][]string{}
	for _, id := range ids {
		r := find("i " + id)
		groups[r] = append(groups[r], id)
	}
	var list [][]string
	for _, g := range groups {
		list = append(list, g)
	}
	sort.Slice(list, func(i, j int) bool { return list[i][0] < list[j][0] })
	const want = 0.30
	rng := rand.New(rand.NewPCG(seed, 0))
	var best []string
	bestDev := math.Inf(1)
	for range 20000 {
		rng.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
		have := map[string]int{}
		var sel []string
		for _, g := range list {
			add := map[string]int{}
			ok := true
			for _, id := range g {
				add[all[id].Class]++
			}
			for cl, n := range add {
				ok = ok && float64(have[cl]+n) <= math.Ceil(want*float64(total[cl]))
			}
			if ok {
				for cl, n := range add {
					have[cl] += n
				}
				sel = append(sel, g...)
			}
		}
		dev := 0.0
		for cl, n := range total {
			dev += math.Abs(float64(have[cl]) - want*float64(n))
		}
		if dev < bestDev {
			bestDev, best = dev, sel
		}
	}
	s := splitFile{Seed: seed, Select: best}
	sort.Strings(s.Select)
	for _, id := range ids {
		if !slices.Contains(s.Select, id) {
			s.Tune = append(s.Tune, id)
		}
	}
	b, _ := json.MarshalIndent(s, "", " ")
	fmt.Printf("%d groups, largest %d; tune %d, select %d\n", len(list), len(slices.MaxFunc(list, func(a, b []string) int { return len(a) - len(b) })), len(s.Tune), len(s.Select))
	for _, cl := range classes {
		n, src := [2]int{}, [2]int{}
		for i, set := range [][]string{s.Tune, s.Select} {
			for _, id := range set {
				if all[id].Class == cl {
					n[i]++
					if len(all[id].sources()) > 0 {
						src[i]++
					}
				}
			}
		}
		fmt.Printf("  %-15s tune %3d (%d with a source)  select %3d (%d)\n", cl, n[0], src[0], n[1], src[1])
	}
	return os.WriteFile(path, b, 0o644)
}

var classes = []string{"patch-failed", "xref-missing", "texture-missing", "xml-load", "exception", "harmony-stack", "assembly", "static-ctor"}

type outcome string

const (
	hit    outcome = "hit"
	wrong  outcome = "wrong"
	silent outcome = "silent"
	over   outcome = "over"
	none   outcome = "none"
)

func (o outcome) agree() bool { return o == hit || o == none }
func (o outcome) blame() bool { return o == wrong || o == over }

func judge(g *gold, r *answer) (outcome, []string) {
	var ns []string
	if r != nil && r.Cluster != nil {
		for _, x := range r.Cluster.Attr {
			if x.Role == "source" && x.Pkg != "" {
				ns = append(ns, strings.ToLower(x.Pkg))
			}
		}
	}
	gs := g.sources()
	switch {
	case len(gs) == 0 && len(ns) == 0:
		return none, ns
	case len(gs) == 0:
		return over, ns
	case len(ns) == 0:
		return silent, ns
	case slices.ContainsFunc(ns, func(p string) bool { return gs[p] }):
		return hit, ns
	}
	return wrong, ns
}

type tally struct {
	n     map[outcome]int
	named int // Mods named as a source
}

func (t *tally) add(o outcome, named int) {
	if t.n == nil {
		t.n = map[outcome]int{}
	}
	t.n[o]++
	t.named += named
}

func (t *tally) line(name string) string {
	n := t.n
	all := n[hit] + n[wrong] + n[silent] + n[over] + n[none]
	return fmt.Sprintf("  %-15s %4d  %4d %5d %6d %4d %4d  %s  %s  %s  %5d", name, all, n[hit], n[wrong], n[silent], n[over], n[none],
		ci(n[hit]+n[none], all), ci(n[hit], n[hit]+n[wrong]+n[over]), ci(n[hit], n[hit]+n[wrong]+n[silent]), t.named)
}

// ci is a rate in percent with its 95% Wilson interval.
func ci(k, n int) string {
	if n == 0 {
		return fmt.Sprintf("%-20s", "-")
	}
	const z = 1.959964
	p, nf := float64(k)/float64(n), float64(n)
	d := 1 + z*z/nf
	m := (p + z*z/(2*nf)) / d
	h := z * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf)) / d
	return fmt.Sprintf("%5.1f [%5.1f-%5.1f] ", 100*p, 100*(m-h), 100*(m+h))
}

func readRun(c *config, run string, ids []string) (map[string]*answer, error) {
	out := map[string]*answer{}
	for _, id := range ids {
		var r answer
		if err := readJSON(filepath.Join(c.Root, "runs", run, id+".json"), &r); err != nil {
			return nil, err
		}
		out[id] = &r
	}
	return out, nil
}

func score(c *config, set, run string, items bool) error {
	all, err := readGold(c)
	if err != nil {
		return err
	}
	ids, err := c.ids(set)
	if err != nil {
		return err
	}
	rs, err := readRun(c, run, ids)
	if err != nil {
		return err
	}
	by, tot := map[string]*tally{}, &tally{}
	var lines []string
	bad, lost := 0, 0
	for _, id := range ids {
		g, r := all[id], rs[id]
		if r.Err != "" {
			bad++
		} else if !r.Found {
			lost++
		}
		o, ns := judge(g, r)
		if by[g.Class] == nil {
			by[g.Class] = &tally{}
		}
		by[g.Class].add(o, len(ns))
		tot.add(o, len(ns))
		if items {
			var gs []string
			for m := range g.sources() {
				gs = append(gs, m)
			}
			sort.Strings(gs)
			lines = append(lines, fmt.Sprintf("  %s %-15s %-6s gold %v %s/%s  named %v %s", id, g.Class, o, gs, g.Answer.CauseType, g.Answer.UnknownWhy, ns, r.Err))
		}
	}
	fmt.Printf("run %s, set %s: %d items, %d errors, %d clusters not found\n", run, set, len(ids), bad, lost)
	fmt.Printf("  %-15s %4s  %4s %5s %6s %4s %4s  %-20s  %-20s  %-20s  %5s\n", "class", "n", "hit", "wrong", "silent", "over", "none", "agree", "precision", "recall", "named")
	for _, cl := range classes {
		if by[cl] != nil {
			fmt.Println(by[cl].line(cl))
		}
	}
	fmt.Println(tot.line("all"))
	if w := weighted(c, by); w != "" {
		fmt.Println(w)
	}
	for _, l := range lines {
		fmt.Println(l)
	}
	return nil
}

// weighted is the agreement and the wrong-blame rate with each class counted by its share of
// all clusters in the logs the set was drawn from (<root>/share.json, "" without one).
func weighted(c *config, by map[string]*tally) string {
	var share map[string]float64
	if readJSON(filepath.Join(c.Root, "share.json"), &share) != nil {
		return ""
	}
	var agree, blame, sum float64
	for cl, t := range by {
		all := 0
		for _, n := range t.n {
			all += n
		}
		w := share[cl] / float64(all)
		agree += w * float64(t.n[hit]+t.n[none])
		blame += w * float64(t.n[wrong]+t.n[over])
		sum += share[cl]
	}
	return fmt.Sprintf("  weighted by class share: agree %.1f, wrong or over %.1f", 100*agree/sum, 100*blame/sum)
}

// compare prints paired counts: items whose agreement was gained or lost from run a to run
// b, and items with new or removed wrong blame.
func compare(c *config, set, a, b string, items bool) error {
	all, err := readGold(c)
	if err != nil {
		return err
	}
	ids, err := c.ids(set)
	if err != nil {
		return err
	}
	ra, err := readRun(c, a, ids)
	if err != nil {
		return err
	}
	rb, err := readRun(c, b, ids)
	if err != nil {
		return err
	}
	type pair struct{ gained, lost, blamed, cleared int }
	by, tot := map[string]*pair{}, &pair{}
	for _, id := range ids {
		g := all[id]
		oa, na := judge(g, ra[id])
		ob, nb := judge(g, rb[id])
		if by[g.Class] == nil {
			by[g.Class] = &pair{}
		}
		for _, p := range []*pair{by[g.Class], tot} {
			if ob.agree() && !oa.agree() {
				p.gained++
			}
			if oa.agree() && !ob.agree() {
				p.lost++
			}
			if ob.blame() && !oa.blame() {
				p.blamed++
			}
			if oa.blame() && !ob.blame() {
				p.cleared++
			}
		}
		if items && (oa != ob || !slices.Equal(na, nb)) {
			fmt.Printf("  %s %-15s %s %v -> %s %v\n", id, g.Class, oa, na, ob, nb)
		}
	}
	fmt.Printf("%s -> %s, set %s: agreement gained %d, lost %d (sign test p = %.3f); wrong blame added %d, removed %d\n", a, b, set, tot.gained, tot.lost, signTest(tot.gained, tot.lost), tot.blamed, tot.cleared)
	for _, cl := range classes {
		if p := by[cl]; p != nil && *p != (pair{}) {
			fmt.Printf("  %-15s gained %d, lost %d; wrong blame added %d, removed %d\n", cl, p.gained, p.lost, p.blamed, p.cleared)
		}
	}
	return nil
}

// signTest is the two-sided exact sign test (McNemar) on the discordant pairs.
func signTest(a, b int) float64 {
	n, k := a+b, min(a, b)
	if n == 0 {
		return 1
	}
	p, c := 0.0, math.Pow(0.5, float64(n))
	for i := 0; i <= k; i++ {
		p += c
		c = c * float64(n-i) / float64(i+1)
	}
	return min(1, 2*p)
}

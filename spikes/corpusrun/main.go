// Spike: run RimArcho's own log attribution and sorter over the HugsLib log corpus
// (docs/research/00 §5 L2, §6.5 "virtual environment"). One research environment in its own
// RIMARCHO home holds the research mod library; each log's mod list becomes the Loadout
// (ModsConfig.xml), then the product code runs unchanged: analysis (patch simulation),
// AnalyzeLogText on the log body (G1), SortInput + order.Sort on the log's order (G2).
//
//	go run ./spikes/corpusrun setup -home H -game D:\RimWorld16 -userdata U -extra <kb>\mods -extra …
//	go run ./spikes/corpusrun run -home H -corpus <RimArcho-corpus>\hugslogs -out results.jsonl [-max N] [-shard i/n] [-ids F]
//
// -shard splits a run over several processes, each with its own home (setup per home) and out
// file; concatenate the out files afterwards.
//
// Only aggregate numbers leave the machine (design §8); results.jsonl stays with the corpus.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime/pprof"
	"sort"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/spikes/internal/jsonl"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: corpusrun setup|run [flags]")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	home := fs.String("home", "", "RimArcho data directory for the research environment (not the user's)")
	game := fs.String("game", `D:\RimWorld16`, "setup: game install (the version the logs were written by)")
	userData := fs.String("userdata", "", "setup: user data root; run writes Config/ModsConfig.xml here")
	workshop := fs.String("workshop", "", "setup: a workshop content/294100 folder")
	rules := fs.String("rules", "", "setup: communityRules.json to install into <home>/cache")
	var extra multi
	fs.Var(&extra, "extra", "setup: extra mod root (repeatable)")
	corpus := fs.String("corpus", "", "run: the hugslogs folder of RimArcho-corpus (parsed.jsonl, raw/)")
	parsed := fs.String("parsed", "", "run: hugslogs parsed records (comma-separated, .gz allowed; default <corpus>/parsed.jsonl)")
	out := fs.String("out", "", "run: results JSONL (appended; logs already in it are skipped)")
	mm := fs.String("mm", "1.6", "setup: the game version the ModsConfig is written for; run: game major.minor of the logs to process")
	cpuprof := fs.String("cpuprofile", "", "write a CPU profile to this file")
	maxN := fs.Int("max", 0, "run: process at most this many logs (0 = all)")
	shard := fs.String("shard", "", "run: i/n, process only the logs whose id hashes to shard i of n (one home per shard)")
	idsFile := fs.String("ids", "", "run: process only the gist ids listed in this file (one per line)")
	fs.BoolVar(&rawMods, "rawmods", false, "run: take the mod list from the raw log header (parsed.jsonl misses [v:]/[ov:] entries)")
	minCov := fs.Float64("mincov", 0.8, "report: coverage threshold for the 'covered' subset")
	fs.Parse(os.Args[2:])
	if os.Args[1] == "report" {
		if err := report(*out, *minCov); err != nil {
			fail(err)
		}
		return
	}
	if *home == "" {
		fail(fmt.Errorf("-home is required"))
	}
	if *cpuprof != "" {
		pf, err := os.Create(*cpuprof)
		if err != nil {
			fail(err)
		}
		pprof.StartCPUProfile(pf)
		defer pprof.StopCPUProfile()
	}
	if os.Getenv("RIMARCHO_HOME") == "" {
		os.Setenv("RIMARCHO_HOME", *home) // the analysis child process, if any, uses the same home
	}
	var err error
	switch os.Args[1] {
	case "setup":
		err = setup(*home, *game, *userData, *workshop, *rules, *mm, extra)
	case "run":
		var sel func(string) bool
		if sel, err = selector(*shard, *idsFile); err == nil {
			if *parsed == "" {
				*parsed = filepath.Join(*corpus, "parsed.jsonl")
			}
			err = run(*home, *corpus, *parsed, *out, *mm, *maxN, sel)
		}
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func open(home string) (*app.App, error) {
	a, err := app.Open(home)
	if err != nil {
		return nil, err
	}
	a.AnalyzeRunner = app.InProcessAnalyze
	return a, nil
}

func setup(home, game, userData, workshop, rules, mm string, extra []string) error {
	if userData == "" {
		return fmt.Errorf("-userdata is required")
	}
	if err := os.MkdirAll(filepath.Join(userData, "Config"), 0o755); err != nil {
		return err
	}
	// An empty list to start with; run replaces it per log.
	if err := writeModsConfig(userData, mm, []string{"ludeon.rimworld"}); err != nil {
		return err
	}
	if rules != "" {
		b, err := os.ReadFile(rules)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(home, "cache"), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(home, "cache", "communityRules.json"), b, 0o644); err != nil {
			return err
		}
	}
	a, err := open(home)
	if err != nil {
		return err
	}
	defer a.Close()
	e, changes, err := a.EnvAdd("corpus", app.EnvSpec{GameRoot: game, UserDataRoot: userData, WorkshopRoot: workshop, Launch: "direct", Extra: extra})
	if err != nil {
		return err
	}
	fmt.Printf("environment %s: game %s (%s), %d source changes\n", e.Name, e.GameRoot, e.GameVersion, len(changes))
	t := time.Now()
	rep, err := a.Scan(false)
	if err != nil {
		return err
	}
	fmt.Printf("scan: %+v in %s\n", rep.Stats, time.Since(t).Round(time.Second))
	return nil
}

func writeModsConfig(userData, version string, active []string) error {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<ModsConfigData>\n  <version>" + version + "</version>\n  <activeMods>\n")
	for _, p := range active {
		b.WriteString("    <li>" + p + "</li>\n")
	}
	b.WriteString("  </activeMods>\n</ModsConfigData>\n")
	return os.WriteFile(env.ModsConfigPath(userData), []byte(b.String()), 0o644)
}

// record is the part of spikes/hugslogs parsed.jsonl this spike reads.
type record struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	MM      string `json:"mm"`
	Version string `json:"version"`
	Mods    []struct {
		Pkg string `json:"pkg"`
	} `json:"mods"`
	Harmony []HPatch `json:"harmony"`
}

// Result is one log's line in results.jsonl.
type Result struct {
	ID         string     `json:"id"`
	Mods       int        `json:"mods"`
	ModsFrom   string     `json:"mods_from,omitempty"` // "raw": the list was read from the raw log (-rawmods)
	Resolved   int        `json:"resolved"`            // entries the research library has (design §5 L2 coverage)
	Missing    []string   `json:"missing,omitempty"`
	AnalysisMS int64      `json:"analysis_ms"`
	AnalysisOK bool       `json:"analysis_ok"`
	Clusters   []RCluster `json:"clusters"`
	Sort       *RSort     `json:"sort,omitempty"`
	Harmony    *RHarmony  `json:"harmony,omitempty"`  // G3; absent in results written before it
	Findings   []RFinding `json:"findings,omitempty"` // G4; absent in results written before it
	Check      *RCheck    `json:"check,omitempty"`    // the check's own timings; absent in results written before it
	Err        string     `json:"err,omitempty"`
}

// RCheck is the analysis's check row and report, as a slow-check report carries them
// (#34): which phase the time went to, per loadout of the corpus.
type RCheck struct {
	Phases     map[string]int64 `json:"phases"` // ms per phase (defs, patches, harmony, save, …)
	ParseMs    int64            `json:"patch_parse_ms"`
	SimMs      int64            `json:"patch_sim_ms"`
	FactsMs    int64            `json:"patch_facts_ms"` // patches − parse − sim, as the report derives it
	Ops        int              `json:"ops"`
	Nodes      int              `json:"nodes"`
	ModsRead   int              `json:"mods_read"`
	ModsCached int              `json:"mods_cached"`
	DLLs       int              `json:"dlls"`
	DLLsCached int              `json:"dlls_cached"`
	CPUMs      int64            `json:"cpu_ms,omitempty"`
	PeakHeapMB int              `json:"peak_heap_mb"`
	// Defs: the Def phase's steps as a slow-check report sends them (round 2 of #34)
	Defs *feedback.TimingDefs `json:"defs,omitempty"`
	// SlowOps: the check's slowest patch operations (round 2 of #34)
	SlowOps []app.CheckOp `json:"slow_ops,omitempty"`
}

// checkOf reads the check row the analysis wrote since began, and its report.
func checkOf(a *app.App, began time.Time) *RCheck {
	rows, err := a.Ops.Recent(oplog.Query{Op: oplog.Check, Since: began.Add(-2 * time.Second), Limit: 1})
	if err != nil || len(rows) == 0 {
		return nil
	}
	p, ok := app.ParseCheckPhases(rows[0].Detail)
	if !ok {
		return nil
	}
	c := &RCheck{Phases: map[string]int64{}}
	for _, ph := range p.Phases {
		c.Phases[ph.Name] += ph.Ms
	}
	if rep, ok := a.CheckReportOf(rows[0].ID); ok {
		c.ParseMs, c.SimMs, c.Ops, c.Nodes = rep.PatchParseMs, rep.PatchSimMs, rep.Ops, rep.Nodes
		c.FactsMs = max(0, c.Phases["patches"]-rep.PatchParseMs-rep.PatchSimMs)
		c.ModsRead, c.ModsCached, c.DLLs, c.DLLsCached, c.PeakHeapMB = rep.ModsRead, rep.ModsCached, rep.DLLs, rep.DLLsCached, rep.PeakHeapMB
		if rep.CPUMs != nil {
			c.CPUMs = *rep.CPUMs
		}
		c.Defs = rep.Defs
		c.SlowOps = rep.SlowestOps
	}
	return c
}

type RCluster struct {
	Key        string   `json:"key"`
	Tpl        string   `json:"tpl"`
	Class      string   `json:"class"`
	Count      int      `json:"count"`
	Confidence string   `json:"conf"`
	Attr       []RAttr  `json:"attr,omitempty"`
	Details    []string `json:"details,omitempty"`
}

type RAttr struct {
	Pkg      string   `json:"pkg"`
	Role     string   `json:"role"`
	Evidence []string `json:"ev"`
}

type RSort struct {
	Nodes      int            `json:"nodes"`
	Edges      map[string]int `json:"edges"`      // constraint edges by kind
	Violations map[string]int `json:"violations"` // edges the log's own order breaks, by kind
	Violated   []RViolation   `json:"violated,omitempty"`
	Cycles     int            `json:"cycles"`
	Moved      int            `json:"moved"` // mods the sorter moves: nodes minus the longest kept subsequence
}

type RViolation struct {
	Kind, From, To string
}

// selector turns -shard i/n and -ids into a filter on gist ids (nil = all).
func selector(shard, idsFile string) (func(string) bool, error) {
	var fs []func(string) bool
	if shard != "" {
		var i, n int
		if _, err := fmt.Sscanf(shard, "%d/%d", &i, &n); err != nil || n < 1 || i < 0 || i >= n {
			return nil, fmt.Errorf("-shard %q: use i/n with 0 <= i < n", shard)
		}
		fs = append(fs, func(id string) bool {
			h := fnv.New32a()
			h.Write([]byte(id))
			return int(h.Sum32()%uint32(n)) == i
		})
	}
	if idsFile != "" {
		b, err := os.ReadFile(idsFile)
		if err != nil {
			return nil, err
		}
		want := map[string]bool{}
		for _, l := range strings.Fields(string(b)) {
			want[l] = true
		}
		fs = append(fs, func(id string) bool { return want[id] })
	}
	if len(fs) == 0 {
		return nil, nil
	}
	return func(id string) bool {
		for _, f := range fs {
			if !f(id) {
				return false
			}
		}
		return true
	}, nil
}

func run(home, corpus, parsed, out, mm string, maxN int, sel func(string) bool) error {
	done := map[string]bool{}
	if f, err := os.Open(out); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 256<<20)
		for sc.Scan() {
			var r struct{ ID string }
			if json.Unmarshal(sc.Bytes(), &r) == nil {
				done[r.ID] = true
			}
		}
		f.Close()
	}
	a, err := open(home)
	if err != nil {
		return err
	}
	defer a.Close()
	st, err := a.Loadout()
	if err != nil {
		return err
	}
	userData := st.Ix.Env.UserDataRoot

	of, err := os.OpenFile(out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer of.Close()
	n := 0
	t0 := time.Now()
	errStop := errors.New("stop")
	err = jsonl.Each(parsed, func(b []byte) error {
		var r record
		if json.Unmarshal(b, &r) != nil || r.Status != "ok" || r.MM != mm || done[r.ID] || sel != nil && !sel(r.ID) {
			return nil
		}
		if maxN > 0 && n >= maxN {
			return errStop
		}
		n++
		res := one(a, userData, corpus, r)
		j, _ := json.Marshal(res)
		of.Write(append(j, '\n'))
		fmt.Printf("%4d %s mods %d resolved %d clusters %d analysis %dms %s (%s elapsed)\n", n, r.ID[:8], res.Mods, res.Resolved,
			len(res.Clusters), res.AnalysisMS, res.Err, time.Since(t0).Round(time.Second))
		return nil
	})
	if err == errStop {
		err = nil
	}
	return err
}

// rawMods: read the mod list from the raw log header instead of parsed.jsonl, whose parser
// skips entries written with [v:…] or [ov:…] instead of [mv:…] (about a third of all entries).
var rawMods bool

var rawModRe = regexp.MustCompile(`\(([^()\s]+)\)((?:\[[a-z]+:[^\]]*\])*): `)

// rawModList is the "Loaded mods:" section of a raw HugsLib upload, in load order.
func rawModList(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	if i := strings.Index(text, "\nLog file contents:\n"); i >= 0 {
		text = text[:i]
	}
	var out []string
	in := false
	for _, l := range strings.Split(text, "\n") {
		switch {
		case l == "Loaded mods:":
			in = true
			continue
		case in && (l == "Active Harmony patches:" || strings.HasPrefix(l, "Harmony versions present:") || strings.HasPrefix(l, "Platform information:")):
			return out, nil
		}
		if in {
			if m := rawModRe.FindStringSubmatch(l); m != nil {
				out = append(out, strings.ToLower(m[1]))
			}
		}
	}
	return out, nil
}

func one(a *app.App, userData, corpus string, r record) *Result {
	res := &Result{ID: r.ID, Mods: len(r.Mods)}
	var pkgs []string
	for _, m := range r.Mods {
		pkgs = append(pkgs, strings.ToLower(m.Pkg))
	}
	if rawMods {
		if p, err := rawModList(filepath.Join(corpus, "raw", r.ID+".txt")); err == nil && len(p) > 0 {
			pkgs = p
			res.Mods, res.ModsFrom = len(p), "raw"
		}
	}
	if err := writeModsConfig(userData, r.Version, pkgs); err != nil {
		res.Err = err.Error()
		return res
	}
	st, err := a.Loadout()
	if err != nil {
		res.Err = err.Error()
		return res
	}
	for _, e := range st.List {
		if e.Instance != "" {
			res.Resolved++
		} else {
			res.Missing = append(res.Missing, e.Missing)
		}
	}
	t := time.Now()
	as, err := a.EnsureAnalysis(nil)
	res.AnalysisMS = time.Since(t).Milliseconds()
	res.AnalysisOK = err == nil
	res.Check = checkOf(a, t)
	if err != nil {
		res.Err = "analysis: " + err.Error()
	}
	body, err := logBody(filepath.Join(corpus, "raw", r.ID+".txt"))
	if err != nil {
		res.Err = err.Error()
		return res
	}
	rep, err := a.AnalyzeLogText(body)
	if err != nil {
		res.Err = "log: " + err.Error()
		return res
	}
	pkgOf := func(inst string) string {
		if m := st.Ix.ByID[inst]; m != nil {
			return strings.ToLower(m.PackageID)
		}
		return inst
	}
	for _, lc := range rep.Clusters {
		c := RCluster{Key: lc.Key, Tpl: lc.Template, Class: lc.Class, Count: lc.Count, Confidence: lc.Confidence, Details: lc.Details}
		for _, at := range lc.Attr {
			c.Attr = append(c.Attr, RAttr{Pkg: pkgOf(at.Instance), Role: at.Role, Evidence: at.Evidence})
		}
		res.Clusters = append(res.Clusters, c)
	}
	if res.AnalysisOK {
		res.Harmony = g3(a, st, r.Harmony)
		g4(a, st, as, rep, res)
	}
	in, err := a.SortInput(st, st.List)
	if err != nil {
		res.Err = "sort: " + err.Error()
		return res
	}
	sr := order.Sort(in)
	s := &RSort{Nodes: len(in.Nodes), Edges: map[string]int{}, Violations: map[string]int{}, Cycles: len(sr.Cycles)}
	name := func(i int) string {
		if in.Nodes[i].PackageID != "" {
			return strings.ToLower(in.Nodes[i].PackageID)
		}
		return in.Nodes[i].Instance
	}
	for _, e := range sr.Edges {
		s.Edges[e.C.Kind]++
		if e.From > e.To { // the log's order loads To before From
			s.Violations[e.C.Kind]++
			s.Violated = append(s.Violated, RViolation{e.C.Kind, name(e.From), name(e.To)})
		}
	}
	s.Moved = len(sr.Order) - lis(sr.Order)
	res.Sort = s
	return res
}

// logBody is the Player.log part of a HugsLib upload.
func logBody(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	if _, body, ok := strings.Cut(text, "\nLog file contents:\n"); ok {
		return body, nil
	}
	if i := strings.Index(text, "\n=== Waylith log ===\n"); i >= 0 {
		return text[i+1:], nil
	}
	return "", fmt.Errorf("no log section")
}

// lis is the length of the longest increasing subsequence: the mods the sorter keeps in place.
func lis(a []int) int {
	var tails []int
	for _, x := range a {
		i := sort.SearchInts(tails, x)
		if i == len(tails) {
			tails = append(tails, x)
		} else {
			tails[i] = x
		}
	}
	return len(tails)
}

// Spike: the missing-game-API check (05 §5.3, analyze.CheckAPI) over every Mod in some
// folders, all treated as enabled (Harmony first, then by packageId), for a game folder.
// Read-only apart from -cache and -out. Measures cold and cached time and writes every
// flagged reference for hand checks (the 2026-12-04 hand check is summarised at
// analyze.apiAreas).
//
//	apicheck -game C:\Games\RimWorld-1.7 -mm 1.7 -mods "<workshop>;<game>\Mods" -cache c -out r.json
package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/dotnet"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/harmony"
)

type dirCache struct {
	dir string
}

func (c *dirCache) Get(k string) ([]byte, bool) {
	b, err := os.ReadFile(filepath.Join(c.dir, k+".json"))
	return b, err == nil
}

func (c *dirCache) Put(k string, b []byte) {
	os.MkdirAll(c.dir, 0o755)
	os.WriteFile(filepath.Join(c.dir, k+".json"), b, 0o644)
}

type aboutXML struct {
	PackageID string   `xml:"packageId"`
	Name      string   `xml:"name"`
	Versions  []string `xml:"supportedVersions>li"`
	Deps      []string `xml:"modDependencies>li>packageId"`
	After     []string `xml:"loadAfter>li"`
	ForceAft  []string `xml:"forceLoadAfter>li"`
}

type modInfo struct {
	Dir, Pkg, Name string
	Declares       bool // About.xml lists mm
	After          []string
	Tag            string // LoadFolders tag or the version folder picked
	DLLs           []content.Asset
}

func main() {
	game := flag.String("game", "", "game folder")
	mm := flag.String("mm", "1.7", "game major.minor")
	mods := flag.String("mods", "", "Mod folders, ';' separated")
	cache := flag.String("cache", "", "cache folder (empty: none)")
	out := flag.String("out", "", "JSON of flagged DLLs")
	workers := flag.Int("workers", 8, "workers")
	runs := flag.Int("runs", 1, "runs (the second and later use the cache)")
	find := flag.String("find", "", "print how references containing this text bound (first run)")
	trace := flag.String("trace", "", "write how-counts by assembly to this file (first run)")
	explain := flag.Bool("explain", false, "list the provider's members of each flagged name")
	dump := flag.String("dump", "", "print a DLL's types, user strings and forwarders, then exit")
	flag.Parse()
	if *dump != "" {
		a, err := dotnet.Open(*dump)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Println("types:", strings.Join(a.TypeNames(), " "))
		fmt.Println("strings:", strings.Join(a.UserStrings(), " | "))
		fmt.Println("forwards:", len(a.Forwards()))
		for _, r := range a.AssemblyRefs() {
			fmt.Println("ref", r.Name)
		}
		return
	}
	managed := env.ManagedDir(*game)
	if managed == "" {
		fmt.Println("no Managed folder in", *game)
		os.Exit(2)
	}
	t0 := time.Now()
	var ms []*modInfo
	for _, root := range strings.Split(*mods, ";") {
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range ents {
			dir := filepath.Join(root, e.Name())
			about, err := os.ReadFile(filepath.Join(dir, "About", "About.xml"))
			if err != nil {
				continue
			}
			m := &modInfo{Dir: dir}
			var ab aboutXML
			dec := xml.NewDecoder(bytes.NewReader(about))
			dec.Strict = false
			dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
			dec.Decode(&ab)
			m.Pkg = strings.ToLower(strings.TrimSpace(ab.PackageID))
			m.Name = strings.TrimSpace(ab.Name)
			for _, x := range append(append(ab.Deps, ab.After...), ab.ForceAft...) {
				m.After = append(m.After, strings.TrimSuffix(strings.ToLower(strings.TrimSpace(x)), "_steam"))
			}
			for _, v := range ab.Versions {
				if strings.TrimSpace(v) == *mm {
					m.Declares = true
				}
			}
			ms = append(ms, m)
		}
	}
	active := map[string]bool{}
	for _, m := range ms {
		active[m.Pkg] = true
	}
	act := func(p string) bool { return active[strings.TrimSuffix(strings.ToLower(p), "_steam")] }
	for _, m := range ms {
		lf, _ := os.ReadFile(filepath.Join(m.Dir, "LoadFolders.xml"))
		r := content.Resolve(m.Dir, string(lf), *mm, act)
		m.Tag = r.Tag
		if m.Tag == "" && len(r.Folders) > 0 {
			m.Tag = filepath.Base(r.Folders[0])
		}
		m.DLLs = content.CodeFiles(m.Dir, r.Folders)
	}
	// load order: Harmony first, then dependencies and loadAfter before their dependents,
	// by packageId otherwise (what the game's sorting gives, near enough)
	sort.SliceStable(ms, func(i, j int) bool { return ms[i].Pkg < ms[j].Pkg })
	byPkg := map[string]*modInfo{}
	for _, m := range ms {
		if byPkg[m.Pkg] == nil {
			byPkg[m.Pkg] = m
		}
	}
	var ordered []*modInfo
	state := map[*modInfo]int{}
	var visit func(m *modInfo)
	visit = func(m *modInfo) {
		if state[m] != 0 {
			return
		}
		state[m] = 1
		for _, p := range m.After {
			if d := byPkg[p]; d != nil {
				visit(d)
			}
		}
		state[m] = 2
		ordered = append(ordered, m)
	}
	if h := byPkg["brrainz.harmony"]; h != nil {
		visit(h)
	}
	for _, m := range ms {
		visit(m)
	}
	ms = ordered
	byInst := map[string]*modInfo{}
	var dlls []analyze.APIDLL
	for _, m := range ms {
		byInst[m.Dir] = m
		for _, a := range m.DLLs {
			// known libraries are not checked but stay providers (as analyze.checkAPI does)
			dlls = append(dlls, analyze.APIDLL{Instance: m.Dir, Pkg: m.Pkg, File: a.Rel, Path: a.Path,
				NoCheck: harmony.SkippedFor(filepath.Base(a.Path), m.Pkg, harmony.DefaultSkip)})
		}
	}
	fmt.Printf("mods %d, DLLs %d, managed %s, listing %v\n", len(ms), len(dlls), managed, time.Since(t0).Round(time.Millisecond))
	in := analyze.APIInput{Managed: managed, DLLs: dlls, Workers: *workers}
	if *cache != "" {
		in.Cache = &dirCache{dir: *cache}
	}
	var tmu sync.Mutex
	hows := map[string]int{}
	if *find != "" || *trace != "" {
		in.Trace = func(file string, ref dotnet.APIRef, how string) {
			tmu.Lock()
			defer tmu.Unlock()
			if *find != "" && strings.Contains(ref.Text, *find) {
				fmt.Printf("  find %s | %c %s %s | %s\n", file, ref.Kind, ref.Scope, ref.Text, how)
			}
			h := how
			if i := strings.Index(h, ": "); i > 0 && !strings.HasPrefix(h, "base") {
				h = h[:i]
			}
			hows[ref.Scope+" | "+h]++
		}
	}
	var res []*analyze.APIResult
	for i := 0; i < *runs; i++ {
		if i == 1 {
			in.Trace = nil
		}
		var st analyze.APIStats
		res, st = analyze.CheckAPI(in)
		fmt.Printf("run %d: %+v\n", i+1, st)
	}
	// summary by area and kind
	area := map[string]int{}
	areaDLL := map[string]int{}
	var flagged []map[string]any
	slow := append([]*analyze.APIResult(nil), res...)
	sort.Slice(slow, func(i, j int) bool { return slow[i].Dur > slow[j].Dur })
	for _, r := range slow[:min(5, len(slow))] {
		fmt.Printf("  slow %v %s %s\n", r.Dur.Round(time.Millisecond), r.Pkg, r.File)
	}
	for _, r := range res {
		if len(r.Missing) == 0 {
			continue
		}
		seen := map[string]bool{}
		for _, m := range r.Missing {
			area[m.Area+" "+m.Kind]++
			if !seen[m.Area] {
				seen[m.Area] = true
				areaDLL[m.Area]++
			}
		}
		mi := byInst[r.Instance]
		from := map[string]string{}
		newer := map[string]string{}
		for _, m := range r.Missing {
			if f := byInst[m.From]; f != nil {
				from[m.Scope] = f.Pkg + " (" + filepath.Base(f.Dir) + ")"
			}
			if f := byInst[m.Newer]; f != nil {
				newer[m.Scope] = f.Pkg + " (" + filepath.Base(f.Dir) + ")"
			}
		}
		flagged = append(flagged, map[string]any{"pkg": r.Pkg, "name": mi.Name, "dir": filepath.Base(mi.Dir), "file": r.File,
			"declares": mi.Declares, "tag": mi.Tag, "missing": r.Missing, "noAssembly": r.NoAssembly, "from": from, "newer": newer})
	}
	var keys []string
	for k := range area {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  refs %-20s %d\n", k, area[k])
	}
	for k, v := range areaDLL {
		fmt.Printf("  DLLs with %-8s %d\n", k, v)
	}
	if *explain {
		rt := analyze.ReadAPIRuntime(managed)
		for _, r := range res {
			for _, m := range r.Missing {
				if m.Kind == "type" {
					continue
				}
				owner, name, _ := strings.Cut(m.Ref, "::")
				if i := strings.IndexByte(name, '('); i >= 0 {
					name = name[:i]
				}
				path := filepath.Join(managed, rt.Redirect(m.Scope)+".dll")
				if mi := byInst[m.From]; mi != nil {
					for _, a := range mi.DLLs {
						if strings.EqualFold(strings.TrimSuffix(filepath.Base(a.Path), ".dll"), m.Scope) {
							path = a.Path
						}
					}
				}
				fmt.Printf("explain %s | %s\n", r.File, m.Ref)
				a, err := dotnet.Open(path)
				if err != nil {
					fmt.Println("   ", err)
					continue
				}
				for d, t := 0, a.APIType(owner); t != nil && d < 8; d++ {
					var keys []string
					for k := range t.Members {
						if strings.Contains(k, ":"+name+"|") {
							keys = append(keys, k)
						}
					}
					sort.Strings(keys)
					fmt.Printf("    %s: %v\n", owner, keys)
					if t.Base == "" || t.BaseScope != "" {
						if t.Base != "" {
							fmt.Printf("    base %s in %s (not followed)\n", t.Base, t.BaseScope)
						}
						break
					}
					owner = t.Base
					t = a.APIType(owner)
				}
			}
		}
	}
	if *trace != "" {
		var ls []string
		for k, v := range hows {
			ls = append(ls, fmt.Sprintf("%8d %s", v, k))
		}
		sort.Strings(ls)
		os.WriteFile(*trace, []byte(strings.Join(ls, "\n")), 0o644)
	}
	if *out != "" {
		b, _ := json.MarshalIndent(flagged, "", " ")
		os.WriteFile(*out, b, 0o644)
	}
}

//go:build windows

// Command texcheck measures what a static missing-texture check before launch would cost
// (2026-12-04 verdict: don't build it; 15–40% precision against real log errors, cosmetic
// findings the game reports better after one launch, and 1.6 would need resources.assets
// read. The 1.7 texture index itself is cheap and exact, about 1 s warm). It is a spike:
// not shipped, not imported by product code.
//
// It indexes the textures every enabled Mod supplies (Textures/ of each load folder, 05 §1)
// and the textures the game ships (RimWorld 1.7: the Assets.zip central directories of the
// game and each DLC), reads every Def's texture paths with ParentName inheritance, and
// reports the paths nothing supplies, per phase with time, bytes read and memory.
//
//	texcheck -game <RimWorld folder> -mods <folder of Mod folders> [-mods …] [-version 1.7]
//	         [-only <file of packageIds or folder names>] [-purge] [-out <dir>]
package main

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/procmem"
	"github.com/klauspost/compress/zstd"
)

func init() { zip.RegisterDecompressor(zstd.ZipMethodWinZip, zstd.ZipDecompressor()) }

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ";") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

type mod struct {
	Root, Pkg, Name string
	Official        bool
	Folders         []string
	HasBundles      bool // AssetBundles/ in a load folder
	Unlisted        int  // bundles without a .manifest: textures this check cannot list
	zipKeys         int
	keys            []string
	defs            []*rawDef
	patchTexOps     int
	defFiles        int
	texFiles        int
}

type rawDef struct {
	Typ, DefName, Name, Parent, MayRequire string
	Abstract                               bool
	Mod                                    int
	F                                      map[string]string // element path (li without index) -> text, only texture-path fields and graphicClass
	res                                    map[string]string
	busy                                   bool
}

type phase struct {
	Name                 string
	Ms                   int64
	ReadBytes, ReadOps   uint64
	OtherOps             uint64
	HeapMB, WSMB, PeakMB float64
}

type miss struct {
	Mod, ModName, DefType, Def, Field, Path, Class, Rule string
	Lenient                                              bool // no key equals the path or starts with path_ or path/
	DefModBundles                                        bool
	Code                                                 bool // under modExtensions/ or comps/: the Mod's code reads it, the game may never load it
}

var (
	pathField = regexp.MustCompile(`(?i)(^|/)(texPath|texturePath|graphicPath|wornGraphicPath|[A-Za-z]*IconPath|[A-Za-z]*GraphicPath|iconPath)$`)
	texExt    = map[string]bool{".png": true, ".dds": true, ".jpg": true, ".jpeg": true, ".psd": true}
)

func main() {
	var modsDirs multiFlag
	game := flag.String("game", "", "RimWorld folder")
	flag.Var(&modsDirs, "mods", "a folder of Mod folders (repeat)")
	version := flag.String("version", "1.7", "game version for load folders")
	only := flag.String("only", "", "file: packageIds or folder names to include (default: every Mod found)")
	purge := flag.Bool("purge", false, "purge the standby list first (cold file cache; needs an administrator)")
	out := flag.String("out", ".", "output folder")
	workers := flag.Int("workers", 8, "parallel Mods")
	noDefs := flag.Bool("nodefs", false, "stop after the texture index (measure what the analysis does not already read)")
	dump := flag.String("dump", "", "write these Assets.zip entries (comma-separated) to -out and stop")
	flag.Parse()
	if *dump != "" {
		dumpEntries(*game, strings.Split(*dump, ","), *out)
		return
	}
	if *purge {
		fmt.Println("purge:", purgeStandby())
	}
	var phases []phase
	mark := startPhase()
	end := func(name string) {
		p := mark.end(name)
		phases = append(phases, p)
		fmt.Printf("%-10s %6d ms  read %7.1f MB in %6d ops  other ops %7d  heap %6.1f MB  ws %6.1f MB\n", name, p.Ms, float64(p.ReadBytes)/1e6, p.ReadOps, p.OtherOps, p.HeapMB, p.WSMB)
		mark = startPhase()
	}

	mods := discover(*game, modsDirs, *version, *only)
	end("discover")

	vanilla, vanillaN := vanillaKeys(*game, mods)
	end("vanilla")

	parallel(len(mods), *workers, func(i int) { scanTextures(mods[i]) })
	keys := map[string]bool{}
	for k := range vanilla {
		keys[k] = true
	}
	texFiles := 0
	for _, m := range mods {
		texFiles += m.texFiles
		for _, k := range m.keys {
			keys[k] = true
		}
	}
	end("textures")

	if *noDefs {
		ws, _, peak := procmem.MB()
		fmt.Printf("keys %d (vanilla %d)  ws %.1f MB  peak %.1f MB\n", len(keys), vanillaN, ws, peak)
		return
	}
	active := map[string]bool{}
	for _, m := range mods {
		active[strings.ToLower(m.Pkg)] = true
	}
	parallel(len(mods), *workers, func(i int) { readDefs(mods[i], i) })
	end("defs")

	misses, refs := check(mods, keys, active)
	end("check")

	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	bundles, patchOps, defFiles, zipMods, zipKeyN, unlisted := 0, 0, 0, 0, 0, 0
	for _, m := range mods {
		if m.HasBundles {
			bundles++
		}
		if m.zipKeys > 0 && !m.Official {
			zipMods++
			zipKeyN += m.zipKeys
		}
		unlisted += m.Unlisted
		patchOps += m.patchTexOps
		defFiles += m.defFiles
	}
	lenient, lenientNoCode := 0, 0
	for _, x := range misses {
		if x.Lenient {
			lenient++
			if !x.Code {
				lenientNoCode++
			}
		}
	}
	ws, priv, peak := procmem.MB()
	summary := map[string]any{
		"mods": len(mods), "vanilla_keys": vanillaN, "mod_texture_files": texFiles, "keys": len(keys),
		"def_files": defFiles, "path_refs": refs, "missing": len(misses), "missing_lenient": lenient,
		"mods_with_bundles": bundles, "mods_with_assets_zip": zipMods, "mod_zip_keys": zipKeyN, "bundles_without_manifest": unlisted, "missing_lenient_not_code": lenientNoCode, "patch_ops_touching_texture_fields": patchOps,
		"phases": phases, "end_ws_mb": ws, "end_private_mb": priv, "peak_ws_mb": peak, "go": runtime.Version(),
	}
	os.MkdirAll(*out, 0o755)
	b, _ := json.MarshalIndent(summary, "", "  ")
	os.WriteFile(filepath.Join(*out, "summary.json"), b, 0o644)
	f, _ := os.Create(filepath.Join(*out, "missing.tsv"))
	w := bufio.NewWriter(f)
	fmt.Fprintln(w, "mod\tmodName\tdefType\tdef\tfield\tpath\tclass\trule\tlenient\tbundles")
	for _, x := range misses {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%v\t%v\n", x.Mod, x.ModName, x.DefType, x.Def, x.Field, x.Path, x.Class, x.Rule, x.Lenient, x.DefModBundles)
	}
	w.Flush()
	f.Close()
	fmt.Printf("mods %d  keys %d (vanilla %d)  refs %d  missing %d (lenient %d)  bundles %d  patch ops on texture fields %d  peak ws %.1f MB\n",
		len(mods), len(keys), vanillaN, refs, len(misses), lenient, bundles, patchOps, peak)
}

// discover lists the Mods: the game's Data/<content> folders (official) and every folder
// with About/About.xml under the -mods folders, with their load folders for the version.
func discover(game string, dirs []string, version, only string) []*mod {
	want := map[string]bool{}
	if only != "" {
		b, err := os.ReadFile(only)
		if err != nil {
			panic(err)
		}
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.ToLower(strings.TrimSpace(l)); l != "" {
				want[l] = true
			}
		}
	}
	var mods []*mod
	data := filepath.Join(game, "Data")
	ents, _ := os.ReadDir(data)
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		root := filepath.Join(data, e.Name())
		pkg := "ludeon.rimworld"
		if e.Name() != "Core" {
			pkg += "." + strings.ToLower(e.Name())
		}
		if len(want) > 0 && !want[pkg] && e.Name() != "Core" {
			continue
		}
		mods = append(mods, &mod{Root: root, Pkg: pkg, Name: e.Name(), Official: true, Folders: []string{root}})
	}
	for _, d := range dirs {
		ents, _ := os.ReadDir(d)
		for _, e := range ents {
			root := filepath.Join(d, e.Name())
			about, err := os.ReadFile(filepath.Join(root, "About", "About.xml"))
			if err != nil {
				continue
			}
			var md struct {
				PackageID string `xml:"packageId"`
				Name      string `xml:"name"`
			}
			dec := xml.NewDecoder(strings.NewReader(string(about)))
			dec.Strict = false
			dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
			dec.Decode(&md)
			pkg, name := strings.TrimSpace(md.PackageID), strings.TrimSpace(md.Name)
			if len(want) > 0 && !want[strings.ToLower(pkg)] && !want[strings.ToLower(e.Name())] {
				continue
			}
			lf, _ := os.ReadFile(filepath.Join(root, "LoadFolders.xml"))
			mods = append(mods, &mod{Root: root, Pkg: pkg, Name: name})
			_ = lf
		}
	}
	active := map[string]bool{}
	for _, m := range mods {
		active[strings.ToLower(m.Pkg)] = true
	}
	for _, m := range mods {
		if m.Official {
			continue
		}
		lf, _ := os.ReadFile(filepath.Join(m.Root, "LoadFolders.xml"))
		r := content.Resolve(m.Root, string(lf), version, func(p string) bool { return active[strings.ToLower(p)] })
		m.Folders = r.Folders
	}
	return mods
}

// dumpEntries writes the named entries of every Assets.zip (the game's and each DLC's).
func dumpEntries(game string, names []string, out string) {
	zips, _ := filepath.Glob(filepath.Join(game, "Data", "*", "Assets.zip"))
	zips = append([]string{filepath.Join(game, "Assets.zip")}, zips...)
	os.MkdirAll(out, 0o755)
	for _, z := range zips {
		r, err := zip.OpenReader(z)
		if err != nil {
			continue
		}
		for _, f := range r.File {
			for _, n := range names {
				if f.Name != n {
					continue
				}
				rc, err := f.Open()
				if err != nil {
					fmt.Println(z, n, err)
					continue
				}
				b, _ := io.ReadAll(rc)
				rc.Close()
				dst := filepath.Join(out, filepath.Base(filepath.Dir(z))+"-"+n)
				os.WriteFile(dst, b, 0o644)
				fmt.Println(dst, len(b), "method", f.Method)
			}
		}
		r.Close()
	}
}

// vanillaKeys lists the textures the game ships: <game>/Assets.zip (Resources/Textures/…)
// and Data/<DLC>/Assets.zip (Textures/…) for Core and the DLCs in the list.
func vanillaKeys(game string, mods []*mod) (map[string]bool, int) {
	keys := map[string]bool{}
	zips := []string{filepath.Join(game, "Assets.zip")}
	for _, m := range mods {
		if m.Official && m.Name != "Core" {
			zips = append(zips, filepath.Join(m.Root, "Assets.zip"))
		}
	}
	for _, z := range zips {
		for _, k := range zipKeys(z, nil) {
			keys[k] = true
		}
	}
	return keys, len(keys)
}

// zipKeys appends the texture keys of a baked Assets.zip (the game's, a DLC's or a Mod's):
// its textures.info, which lists every texture of the bake (some have no central
// directory entry of their own), and its central directory. No texture is read.
func zipKeys(z string, keys []string) []string {
	r, err := zip.OpenReader(z)
	if err != nil {
		fmt.Println("zip:", err)
		return keys
	}
	defer r.Close()
	for _, f := range r.File {
		if f.Name == "textures.info" {
			rc, err := f.Open()
			if err != nil {
				fmt.Println("textures.info:", err)
				continue
			}
			sc := bufio.NewScanner(rc)
			sc.Buffer(make([]byte, 1<<20), 1<<20)
			for sc.Scan() {
				if fs := strings.Fields(sc.Text()); len(fs) > 0 {
					if k, ok := vanillaKey(fs[0]); ok {
						keys = append(keys, k)
					}
				}
			}
			rc.Close()
			continue
		}
		if k, ok := vanillaKey(f.Name); ok {
			keys = append(keys, k)
		}
	}
	return keys
}

// manifestKeys appends the textures Unity's .manifest files list for the bundles in dir
// ("- Assets/Data/<packageId>/Textures/<path>.png"); a bundle without one is counted.
func manifestKeys(dir string, keys []string, unlisted int) ([]string, int) {
	ents, _ := os.ReadDir(dir)
	have := map[string]bool{}
	for _, e := range ents {
		if strings.HasSuffix(strings.ToLower(e.Name()), ".manifest") {
			have[strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))] = true
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			for _, l := range strings.Split(string(b), "\n") {
				l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- "))
				i := strings.Index(strings.ToLower(l), "/textures/")
				if !strings.HasPrefix(l, "Assets/") || i < 0 {
					continue
				}
				n := l[i+len("/textures/"):]
				if e := strings.ToLower(filepath.Ext(n)); texExt[e] {
					keys = append(keys, strings.ToLower(n[:len(n)-len(e)]))
				}
			}
		}
	}
	for _, e := range ents {
		n := strings.ToLower(e.Name())
		if !e.IsDir() && filepath.Ext(n) != ".manifest" && !strings.Contains(n, "shader") && !have[strings.TrimSuffix(n, filepath.Ext(n))] && !have[n] {
			unlisted++
		}
	}
	return keys, unlisted
}

// vanillaKey is the content path of a baked texture entry, "Resources/Textures/<path>.<ext>.dds.split"
// (the game) or "Textures/<path>.<ext>.dds.split" (a DLC).
func vanillaKey(n string) (string, bool) {
	{
		{
			switch {
			case strings.HasPrefix(n, "Resources/Textures/"):
				n = n[len("Resources/Textures/"):]
			case strings.HasPrefix(n, "Textures/"):
				n = n[len("Textures/"):]
			default:
				return "", false
			}
			n = strings.TrimSuffix(n, ".split")
			n = strings.TrimSuffix(n, ".dds")
			if e := strings.ToLower(filepath.Ext(n)); texExt[e] {
				n = n[:len(n)-len(e)]
			}
			return strings.ToLower(n), true
		}
	}
}

// scanTextures lists Textures/ of each load folder: names only, no file is opened.
func scanTextures(m *mod) {
	for _, f := range m.Folders {
		ents, err := os.ReadDir(f)
		if err != nil {
			continue
		}
		for _, e := range ents {
			ln := strings.ToLower(e.Name())
			if ln == "assets.zip" {
				before := len(m.keys)
				m.keys = zipKeys(filepath.Join(f, e.Name()), m.keys)
				m.zipKeys += len(m.keys) - before
			}
			if ln == "assetbundles" {
				m.HasBundles = true
				m.keys, m.Unlisted = manifestKeys(filepath.Join(f, e.Name()), m.keys, m.Unlisted)
			}
			if !e.IsDir() || ln != "textures" {
				continue
			}
			base := filepath.Join(f, e.Name())
			filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				ext := strings.ToLower(filepath.Ext(p))
				if !texExt[ext] {
					return nil
				}
				rel, _ := filepath.Rel(base, p)
				m.keys = append(m.keys, strings.TrimSpace(strings.ToLower(filepath.ToSlash(rel[:len(rel)-len(ext)]))))
				m.texFiles++
				return nil
			})
		}
	}
}

// readDefs reads Defs/**/*.xml of the load folders (a file at the same relative path in a
// lower-priority folder is skipped, as the game does) and counts patch operations that name
// a texture field.
func readDefs(m *mod, idx int) {
	seen := map[string]bool{}
	for _, f := range m.Folders {
		for _, sub := range []string{"Defs", "Patches"} {
			base := filepath.Join(f, sub)
			filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(p), ".xml") {
					return nil
				}
				rel, _ := filepath.Rel(f, p)
				rel = strings.ToLower(rel)
				if seen[rel] {
					return nil
				}
				seen[rel] = true
				b, err := os.ReadFile(p)
				if err != nil {
					return nil
				}
				if sub == "Patches" {
					m.patchTexOps += patchTexOps(b)
					return nil
				}
				m.defFiles++
				m.defs = append(m.defs, parseDefs(b, idx)...)
				return nil
			})
		}
	}
}

var patchTex = regexp.MustCompile(`(?i)<xpath>[^<]*(texPath|graphicData|IconPath|wornGraphicPath|graphicPath)[^<]*</xpath>`)

func patchTexOps(b []byte) int { return len(patchTex.FindAll(b, -1)) }

// parseDefs reads the Defs of one file: each top element's attributes and the texture-path
// fields and graphic classes under it, by element path.
func parseDefs(b []byte, modIdx int) []*rawDef {
	dec := xml.NewDecoder(strings.NewReader(string(b)))
	dec.Strict = false
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	var out []*rawDef
	var stack []string
	var cur *rawDef
	var text strings.Builder
	for {
		t, err := dec.Token()
		if err != nil {
			break
		}
		switch t := t.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			text.Reset()
			if len(stack) == 2 {
				cur = &rawDef{Typ: t.Name.Local, Mod: modIdx, F: map[string]string{}}
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "Name":
						cur.Name = a.Value
					case "ParentName":
						cur.Parent = a.Value
					case "Abstract":
						cur.Abstract = strings.EqualFold(a.Value, "true")
					case "MayRequire":
						cur.MayRequire = a.Value
					}
				}
			}
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			if cur != nil && len(stack) >= 3 {
				p := strings.Join(stack[2:], "/")
				v := strings.TrimSpace(text.String())
				switch {
				case p == "defName":
					cur.DefName = v
				case v != "" && (pathField.MatchString(p) || strings.HasSuffix(p, "graphicClass")):
					if _, dup := cur.F[p]; !dup {
						cur.F[p] = v
					}
				}
			}
			if len(stack) == 2 && cur != nil {
				out = append(out, cur)
				cur = nil
			}
			text.Reset()
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return out
}

// check resolves inheritance and tests every concrete Def's texture paths.
func check(mods []*mod, keys map[string]bool, active map[string]bool) ([]miss, int) {
	byName := map[string][]*rawDef{}
	var all []*rawDef
	for _, m := range mods {
		for _, d := range m.defs {
			all = append(all, d)
			if d.Name != "" {
				byName[d.Name] = append(byName[d.Name], d)
			}
		}
	}
	var resolve func(d *rawDef, depth int) map[string]string
	resolve = func(d *rawDef, depth int) map[string]string {
		if d.res != nil {
			return d.res
		}
		r := map[string]string{}
		if list := byName[d.Parent]; d.Parent != "" && len(list) > 0 && !d.busy && depth < 32 {
			var p *rawDef
			for i := len(list) - 1; i >= 0; i-- {
				if list[i].Mod == d.Mod && list[i] != d {
					p = list[i]
					break
				}
			}
			if p == nil && list[len(list)-1] != d {
				p = list[len(list)-1]
			}
			if p != nil {
				d.busy = true
				for k, v := range resolve(p, depth+1) {
					r[k] = v
				}
				d.busy = false
			}
		}
		for k, v := range d.F {
			r[k] = v
		}
		d.res = r
		return r
	}
	// prefix index for path_ and path/ lookups
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	hasPrefix := func(p string) bool {
		i := sort.SearchStrings(sorted, p)
		return i < len(sorted) && strings.HasPrefix(sorted[i], p)
	}
	var out []miss
	refs := 0
	for _, d := range all {
		if d.Abstract || !mayRequire(d.MayRequire, active) {
			continue
		}
		r := resolve(d, 0)
		for field, v := range r {
			if !pathField.MatchString(field) || strings.Contains(v, "{") {
				continue
			}
			refs++
			p := strings.ToLower(strings.Trim(strings.ReplaceAll(v, `\`, "/"), "/"))
			class := ""
			if i := strings.LastIndex(field, "/"); i >= 0 {
				class = r[field[:i]+"/graphicClass"]
			} else {
				class = r["graphicClass"]
			}
			rule, ok := "single", keys[p]
			short := class[strings.LastIndex(class, ".")+1:]
			switch {
			case folderClass(short):
				rule, ok = "folder", hasPrefix(p+"/")
			case strings.Contains(short, "Multi") || strings.HasPrefix(strings.ToLower(field[strings.LastIndex(field, "/")+1:]), "worn") || strings.Contains(strings.ToLower(field), "bodynaked") || strings.Contains(strings.ToLower(field), "headtype"):
				rule = "facings"
				ok = keys[p+"_south"] || keys[p+"_north"] || keys[p+"_east"] || keys[p+"_west"] || hasPrefix(p+"_")
			}
			if ok {
				continue
			}
			m := mods[d.Mod]
			name := d.DefName
			if name == "" {
				name = d.Name
			}
			out = append(out, miss{Mod: m.Pkg, ModName: m.Name, DefType: d.Typ, Def: name, Field: field, Path: v, Class: class, Rule: rule,
				Lenient: !keys[p] && !hasPrefix(p+"_") && !hasPrefix(p+"/"), DefModBundles: m.HasBundles,
				Code: strings.HasPrefix(field, "modExtensions/") || strings.HasPrefix(field, "comps/")})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Mod != out[j].Mod {
			return out[i].Mod < out[j].Mod
		}
		return out[i].Path < out[j].Path
	})
	return out, refs
}

func folderClass(c string) bool {
	switch {
	case strings.Contains(c, "Appearances"), strings.Contains(c, "StackCount"), strings.Contains(c, "Cluster"),
		strings.Contains(c, "Random") && !strings.Contains(c, "RandomRotated"), strings.Contains(c, "Collection"):
		return true
	}
	switch c {
	case "Graphic_Flicker", "Graphic_Genepack", "Graphic_MealVariants", "Graphic_Indexed":
		return true
	}
	return false
}

func mayRequire(v string, active map[string]bool) bool {
	for _, p := range strings.Split(v, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" && !active[p] {
			return false
		}
	}
	return true
}

func parallel(n, workers int, fn func(i int)) {
	var wg sync.WaitGroup
	ch := make(chan int)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				fn(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		ch <- i
	}
	close(ch)
	wg.Wait()
}

type phaseMark struct {
	t  time.Time
	io ioCounters
}

func startPhase() phaseMark { return phaseMark{t: time.Now(), io: readIO()} }

func (m phaseMark) end(name string) phase {
	io := readIO()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	ws, _, peak := procmem.MB()
	return phase{Name: name, Ms: time.Since(m.t).Milliseconds(), ReadBytes: io.ReadBytes - m.io.ReadBytes, ReadOps: io.ReadOps - m.io.ReadOps,
		OtherOps: io.OtherOps - m.io.OtherOps, HeapMB: float64(ms.HeapInuse) / (1 << 20), WSMB: ws, PeakMB: peak}
}

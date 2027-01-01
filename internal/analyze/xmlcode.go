package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/content"
	"github.com/ToumanLin/RimArcho/internal/dotnet"
	"github.com/ToumanLin/RimArcho/internal/harmony"
)

// XMLCodeCache is an AssemblyCache that also keeps what the broken reference check takes
// from a DLL (dotnet.XMLCode, encoded), by the DLL's sum: with it a repeated check opens no
// DLL for its classes.
type XMLCodeCache interface {
	XMLCode(sum string) (string, bool)
	PutXMLCode(sum, code string)
}

// readXMLCode reads a DLL for its classes (tests count the reads).
var readXMLCode = os.ReadFile

// xmlCode is the encoded dotnet.XMLCode of a DLL; "" when it is not a .NET assembly.
func xmlCode(c AssemblyCache, path string, f DLLFile, listed bool) (code string, err error) {
	sums, _ := c.(DLLSums)
	codes, _ := c.(XMLCodeCache)
	listed = listed && sums != nil
	if listed && codes != nil {
		if sum, ok := sums.Sum(f); ok {
			if code, ok := codes.XMLCode(sum); ok {
				return code, nil
			}
		}
	}
	b, err := readXMLCode(path)
	if err != nil {
		return "", err
	}
	sum := ""
	if codes != nil {
		h := sha256.Sum256(b)
		sum = hex.EncodeToString(h[:])
		if listed && int64(len(b)) == f.Size {
			sums.PutSum(f, sum)
		}
		if code, ok := codes.XMLCode(sum); ok {
			return code, nil
		}
	}
	defer func() {
		if p := recover(); p != nil { // a malformed DLL must not end the check
			code, err = "", fmt.Errorf("cannot read %s: %v", filepath.Base(path), p)
		}
	}()
	a, err := dotnet.OpenBytes(b)
	if err == nil {
		code = a.XMLCode().Encode()
	}
	if codes != nil {
		codes.PutXMLCode(sum, code)
	}
	return code, nil
}

// listCode is the classes of a list: the game's, then each enabled Mod's in load order.
type listCode struct {
	world *xmlWorld
	parts []string
	loads map[string]bool // instances with a DLL that loads assemblies from bytes
	// renames are the DLLs that may give a missing class a new name; old is every string in
	// them, once asked for
	renames []string
	old     map[string]bool
	// unread: a DLL could not be read, so a class that seems missing may be in it
	unread bool
}

// startCode reads the classes beside the patch simulation; xmlRefs takes them from r.codes.
func (r *run) startCode() {
	if r.in.Managed == "" {
		return // another game version is analysed
	}
	r.codes = make(chan *listCode, 1)
	go func() { r.codes <- r.loadCode() }()
}

// loadCode reads the classes of the game and the enabled Mods; nil without the game's.
func (r *run) loadCode() *listCode {
	game := map[string]bool{}
	ents, err := os.ReadDir(r.in.Managed)
	if err != nil {
		return nil
	}
	var own fs.FileInfo
	for _, e := range ents {
		n := strings.ToLower(e.Name())
		if b, ok := strings.CutSuffix(n, ".dll"); ok {
			game[b] = true
			if b == "assembly-csharp" {
				own, _ = e.Info()
			}
		}
	}
	if own == nil {
		return nil
	}
	type dll struct {
		mod  *Mod
		path string
		file DLLFile
		ok   bool
		code string
		err  error
	}
	path := filepath.Join(r.in.Managed, own.Name())
	now := time.Now()
	dlls := []*dll{{path: path, file: DLLFile{Instance: "game", Rel: path, Snap: []byte("game"), Size: own.Size(), MTime: own.ModTime().UnixNano()}, ok: own.ModTime().Before(now.Add(-packRacy))}}
	perMod := make([][]content.Asset, len(r.active))
	r.in.eachMod("classes", r.active, func(i int, m *Mod) { perMod[i] = content.CodeFiles(m.Dir, r.folders[m.Instance]) })
	for i, m := range r.active {
		for _, a := range perMod[i] {
			f, ok := dllFile(m, a, now)
			dlls = append(dlls, &dll{mod: m, path: a.Path, file: f, ok: ok})
		}
	}
	each(len(dlls), r.in.Workers, func(i int) {
		d := dlls[i]
		d.code, d.err = xmlCode(r.in.Assemblies, d.path, d.file, d.ok)
	})
	if dlls[0].code == "" {
		return nil
	}
	lc := &listCode{world: newXMLWorld(), loads: map[string]bool{}}
	seen := map[string]bool{}
	for i, d := range dlls {
		if d.err != nil {
			lc.unread = true
			continue
		}
		if d.code == "" {
			continue
		}
		c, types := dotnet.DecodeXMLCode(d.code)
		if i > 0 {
			// the game keeps its own copy of an assembly, and the first of two Mods'
			n := strings.ToLower(c.Name)
			if game[n] || seen[n] {
				continue
			}
			seen[n] = true
			lc.parts = append(lc.parts, c.Parts...)
			// a library brings no classes for XML (Harmony loads the methods it builds)
			lib := d.mod.Pkg == "brrainz.harmony" || harmony.Skipped(filepath.Base(d.path), harmony.DefaultSkip)
			if c.Renames && !lib {
				lc.renames = append(lc.renames, d.path)
			}
			if c.Loads && !lib {
				lc.loads[d.mod.Instance] = true
			}
		}
		lc.world.add(types)
	}
	if lc.world.def == nil {
		return nil
	}
	return lc
}

// renamed reports whether a Mod's code that renames classes knows name.
func (lc *listCode) renamed(name string) bool {
	if lc.old == nil {
		lc.old = map[string]bool{}
		for _, p := range lc.renames {
			if a, err := dotnet.Open(p); err == nil {
				for _, s := range a.UserStrings() {
					lc.old[s] = true
				}
			}
		}
	}
	return lc.old[name] || lc.old[name[strings.LastIndexAny(name, ".+")+1:]]
}

// plainCodeFile: what usually lies beside DLLs and holds no code of its own.
var plainCodeFile = map[string]bool{".dll": true, ".pdb": true, ".mdb": true, ".xml": true, ".config": true, ".txt": true,
	".md": true, ".json": true, ".so": true, ".dylib": true, ".cs": true, ".csproj": true, ".cache": true, ".png": true, ".ini": true, ".lib": true, ".exp": true}

// otherCode finds code of a Mod that the game does not load itself but the Mod may: DLLs
// outside the folders the game reads, and files of an unknown kind beside the DLLs
// (Nivarian Race ships its classes in .rimunity files).
type otherCode struct {
	dlls   []string        // the other DLLs of the folders that load
	opaque bool            // a file of an unknown kind
	types  map[string]bool // the class names of dlls, lower case, once read
}

func (r *run) findOtherCode(m *Mod) *otherCode {
	o := &otherCode{}
	loaded := map[string]bool{}
	for _, a := range content.CodeFiles(m.Dir, r.folders[m.Instance]) {
		loaded[strings.ToLower(a.Path)] = true
	}
	var tops []string // the first folders under the Mod that load
	for _, f := range r.folders[m.Instance] {
		if rel, err := filepath.Rel(m.Dir, f); err == nil {
			tops = append(tops, strings.ToLower(strings.Split(filepath.ToSlash(rel), "/")[0]))
		}
	}
	filepath.WalkDir(m.Dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		n := strings.ToLower(e.Name())
		if e.IsDir() {
			if otherCodeSkip[n] || strings.HasPrefix(n, ".") && p != m.Dir || filepath.Dir(p) == filepath.Clean(m.Dir) && versionFolder(n) && !containsString(tops, n) {
				return filepath.SkipDir
			}
			return nil
		}
		switch ext := filepath.Ext(n); {
		case ext == ".dll":
			if !loaded[strings.ToLower(p)] {
				o.dlls = append(o.dlls, p)
			}
		case !plainCodeFile[ext] && strings.Contains(strings.ToLower(filepath.ToSlash(p)), "/assemblies/"):
			if fi, err := e.Info(); err == nil && fi.Size() >= 4<<10 {
				o.opaque = true
			}
		}
		return nil
	})
	return o
}

// otherCodeSkip: folders without code the game or a Mod loads.
var otherCodeSkip = map[string]bool{"textures": true, "sounds": true, "languages": true, "defs": true, "patches": true, "source": true, "src": true, "obj": true, "about": true, "news": true, "materials": true, "assetbundles": true}

func versionFolder(n string) bool {
	a, b, ok := strings.Cut(strings.TrimPrefix(n, "v"), ".")
	return ok && a == "1" && b != "" && strings.Trim(b, "0123456789") == ""
}

func containsString(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// has reports whether the other code may hold class name.
func (o *otherCode) has(name string) bool {
	if o.opaque {
		return true
	}
	if o.types == nil {
		o.types = map[string]bool{}
		for _, p := range o.dlls {
			code, err := xmlCode(nil, p, DLLFile{}, false)
			if err != nil {
				o.opaque = true
				return true
			}
			_, types := dotnet.DecodeXMLCode(code)
			for _, l := range types {
				n := strings.ToLower(dotnet.XMLTypeName(l))
				o.types[n] = true
				if i := strings.LastIndexAny(n, ".+"); i >= 0 {
					o.types[n[i+1:]] = true
				}
			}
		}
	}
	return o.types[strings.ToLower(name)]
}

// Package content resolves a mod's effective content (05 §1): the load folders the game
// uses for the environment's version and the current Loadout, and the XML assets in them.
// Semantics follow ModContentPack.InitLoadFolders and DirectXmlLoader.XmlAssetsInModFolder
// (the M0 xpathcompat spike).
package content

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/textenc"
)

// Active reports whether a packageId (lower case, no _steam suffix) is in the Loadout.
type Active func(pkg string) bool

// Resolved is a mod's effective content layout.
type Resolved struct {
	Folders []string // absolute, highest priority first
	// Conds is the outcome of every conditional LoadFolders entry, e.g.
	// "IfModActive=a.b:1;IfModNotActive=c.d:0". It is part of the cache key (05 §1).
	Conds string
	// Tag is the LoadFolders version tag used ("" without LoadFolders.xml).
	Tag string
	// Requires maps a loaded conditional folder to the packageIds its IfModActive /
	// IfModActiveAll condition names: content there targets those mods.
	Requires map[string][]string
	// Skipped are the picked tag's conditional folders that do not load with this list,
	// with their conditions (for `folder-inactive`: a patch whose target is only there).
	Skipped []Skipped
	// Conditional: loaded folders that only a condition loads (no unconditional entry
	// names them), for DefKey.
	Conditional map[string]bool
}

// Skipped is a conditional LoadFolders folder that does not load: Needs are the packageIds
// its IfModActive / IfModActiveAll names, Not those its IfModNotActive names.
type Skipped struct {
	Folder string // absolute
	Needs  []string
	All    bool // Needs must all be active (IfModActiveAll); else any one
	Not    []string
}

// Key identifies the ordered effective folders of this snapshot. mm has already been
// resolved into Folders; it must not prevent sharing identical content across versions.
func (r *Resolved) Key(snapHash []byte, _ string) string {
	return FolderKey(snapHash, r.Folders)
}

// DefKey is Key over the folders that can hold facts: a folder only a condition loads and
// that has no Defs, Assemblies or Lunar/Components folder (patches, textures, languages)
// adds no Def or DLL fact, so the facts of the two lists it is in or out of are the same,
// and so is this key (#34: a Mod with IfModActive patch folders got a new key, and was
// read, written and deleted again, whenever a list change flipped one). has reports
// whether a folder has one of those (HasFactFolders); nil keeps every folder.
func (r *Resolved) DefKey(snapHash []byte, has func(dir string) bool) string {
	if has == nil || len(r.Conditional) == 0 {
		return FolderKey(snapHash, r.Folders)
	}
	kept := make([]string, 0, len(r.Folders))
	for _, f := range r.Folders {
		if !r.Conditional[f] || has(f) {
			kept = append(kept, f)
		}
	}
	return FolderKey(snapHash, kept)
}

// HasFactFolders reports whether dir has a Defs, Assemblies or Lunar/Components folder:
// the folders the Def and DLL facts are read from (Assets, CodeFiles).
func HasFactFolders(dir string) bool {
	for _, sub := range []string{"Defs", "Assemblies", "Lunar/Components"} {
		if fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(sub))); err == nil && fi.IsDir() {
			return true
		}
	}
	return false
}

// FolderKey preserves priority and duplicate entries: both affect resource enumeration.
func FolderKey(snapHash []byte, folders []string) string {
	normalized := make([]string, len(folders))
	for i, f := range folders {
		normalized[i] = filepath.ToSlash(filepath.Clean(f))
	}
	data, _ := json.Marshal(normalized)
	return fmt.Sprintf("%x|f%x", snapHash, sha256.Sum256(data))
}

type lfEntry struct {
	folder                 string
	anyOf, allOf, notAnyOf []string
	condText               string
}

// Resolve computes the load folders of the mod at root. loadFoldersXML is the verbatim
// LoadFolders.xml from the declaration ("" if none); mm is the game's major.minor.
func Resolve(root, loadFoldersXML, mm string, active Active) Resolved {
	return ResolveFS(root, loadFoldersXML, mm, active, os.ReadDir)
}

// ResolveFS is Resolve with directory access supplied by the caller (05 §1).
func ResolveFS(root, loadFoldersXML, mm string, active Active, readDir func(string) ([]fs.DirEntry, error)) Resolved {
	if active == nil {
		active = func(string) bool { return false }
	}
	var r Resolved
	if lf := parseLoadFolders(loadFoldersXML); len(lf) > 0 {
		tag := pickTag(lf, mm)
		if pick, ok := lf[tag]; ok {
			r.Tag = tag
			var conds []string
			plain := map[string]bool{}
			for i := len(pick) - 1; i >= 0; i-- {
				e := pick[i]
				ok := shouldLoad(e, active)
				if e.condText != "" {
					b := "0"
					if ok {
						b = "1"
					}
					conds = append(conds, e.condText+":"+b)
				}
				if !ok && e.condText != "" {
					r.Skipped = append(r.Skipped, Skipped{Folder: filepath.Join(root, e.folder),
						Needs: append(append([]string{}, e.anyOf...), e.allOf...), All: len(e.allOf) > 0, Not: e.notAnyOf})
				}
				if ok {
					f := filepath.Join(root, e.folder)
					r.Folders = append(r.Folders, f)
					if e.condText == "" {
						plain[f] = true
					} else {
						if r.Conditional == nil {
							r.Conditional = map[string]bool{}
						}
						r.Conditional[f] = true
					}
					if req := append(append([]string{}, e.anyOf...), e.allOf...); len(req) > 0 {
						if r.Requires == nil {
							r.Requires = map[string][]string{}
						}
						r.Requires[f] = req
					}
				}
			}
			for f := range plain {
				delete(r.Conditional, f)
			}
			sort.Strings(conds)
			r.Conds = strings.Join(conds, ";")
			return r
		}
	}
	ents, _ := readDir(root)
	vs := versionDirs(ents)
	best := ""
	for _, v := range vs { // ascending
		if versionLE(trimV(v), mm) {
			best = v
		}
	}
	if best == "" && len(vs) > 0 {
		best = vs[0] // none at or below: the lowest
	}
	for _, v := range vs {
		if trimV(v) == mm {
			best = v
		}
	}
	if best != "" {
		r.Folders = append(r.Folders, filepath.Join(root, best))
	}
	for _, e := range ents {
		if e.IsDir() && strings.EqualFold(e.Name(), "Common") {
			r.Folders = append(r.Folders, filepath.Join(root, e.Name()))
			break
		}
	}
	r.Folders = append(r.Folders, root)
	return r
}

// pickTag: the exact version, else the highest tag not above it, else "default", else the
// lowest (05 §1).
func pickTag(lf map[string][]lfEntry, mm string) string {
	if _, ok := lf[mm]; ok {
		return mm
	}
	var tags []string
	for k := range lf {
		if isVersion(k) {
			tags = append(tags, k)
		}
	}
	sort.Slice(tags, func(i, j int) bool { return versionLess(tags[i], tags[j]) })
	best := ""
	for _, t := range tags {
		if versionLE(t, mm) {
			best = t
		}
	}
	switch {
	case best != "":
		return best
	case lf["default"] != nil:
		return "default"
	case len(tags) > 0:
		return tags[0]
	}
	return ""
}

func shouldLoad(e lfEntry, active Active) bool {
	anyActive := func(ids []string) bool {
		for _, id := range ids {
			if active(id) {
				return true
			}
		}
		return false
	}
	if len(e.anyOf) > 0 && !anyActive(e.anyOf) {
		return false
	}
	for _, id := range e.allOf {
		if !active(id) {
			return false
		}
	}
	return len(e.notAnyOf) == 0 || !anyActive(e.notAnyOf)
}

func parseLoadFolders(s string) map[string][]lfEntry {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	dec := xml.NewDecoder(bytes.NewReader(textenc.UTF8([]byte(s))))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	dec.Strict = false
	out := map[string][]lfEntry{}
	depth := 0
	var key string
	var cur *lfEntry
	var text strings.Builder
	split := func(v string) []string {
		var r []string
		for _, p := range strings.Split(v, ",") {
			if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
				r = append(r, strings.TrimSuffix(p, "_steam"))
			}
		}
		return r
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch depth {
			case 2:
				key = strings.TrimPrefix(strings.ToLower(t.Name.Local), "v")
				if _, ok := out[key]; !ok {
					out[key] = []lfEntry{}
				}
			case 3:
				cur = &lfEntry{}
				text.Reset()
				var conds []string
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "IfModActive", "IfDLCActive":
						cur.anyOf = append(cur.anyOf, split(a.Value)...)
					case "IfModActiveAll":
						cur.allOf = append(cur.allOf, split(a.Value)...)
					case "IfModNotActive", "IfDLCNotActive":
						cur.notAnyOf = append(cur.notAnyOf, split(a.Value)...)
					default:
						continue
					}
					conds = append(conds, a.Name.Local+"="+strings.ToLower(strings.TrimSpace(a.Value)))
				}
				cur.condText = strings.Join(conds, "&")
			}
		case xml.CharData:
			if depth == 3 {
				text.Write(t)
			}
		case xml.EndElement:
			if depth == 3 && cur != nil {
				cur.folder = strings.TrimSpace(text.String())
				if cur.folder == "/" || cur.folder == `\` {
					cur.folder = ""
				}
				out[key] = append(out[key], *cur)
				cur = nil
			}
			depth--
		}
	}
	return out
}

var verRe = regexp.MustCompile(`^[vV]?\d+\.\d+$`)

func isVersion(s string) bool { return verRe.MatchString(s) }

// IsVersionFolder reports whether a folder name is a game version ("1.6", "v1.5").
func IsVersionFolder(s string) bool { return isVersion(s) }

func trimV(s string) string { return strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V") }

func versionParts(s string) (int, int) {
	var a, b int
	fmt.Sscanf(trimV(s), "%d.%d", &a, &b)
	return a, b
}

func versionLE(a, b string) bool {
	a1, a2 := versionParts(a)
	b1, b2 := versionParts(b)
	return a1 < b1 || a1 == b1 && a2 <= b2
}

func versionLess(a, b string) bool { return versionLE(a, b) && !versionLE(b, a) }

// versionDirs returns version-named directories in ascending version order.
func versionDirs(ents []fs.DirEntry) []string {
	var vs []string
	for _, e := range ents {
		if e.IsDir() && isVersion(e.Name()) {
			vs = append(vs, e.Name())
		}
	}
	sort.Slice(vs, func(i, j int) bool { return versionLess(vs[i], vs[j]) })
	return vs
}

// Asset is one XML file of the effective content.
type Asset struct {
	Path string // absolute
	Rel  string // relative to the mod root, forward slashes
	// Size and MTime (Unix nanoseconds) as the folder's listing gave them, without opening
	// the file; MTime 0: not known, or not a regular file (a link's are not its target's)
	Size, MTime int64
}

// listed fills in what the listing said about the file.
func (a Asset) listed(e os.DirEntry) Asset {
	if e.Type().IsRegular() {
		if fi, err := e.Info(); err == nil {
			a.Size, a.MTime = fi.Size(), fi.ModTime().UnixNano()
		}
	}
	return a
}

// Assets lists *.xml under <folder>/<sub> for each load folder, highest priority first,
// de-duplicated by path relative to the load folder. Order approximates .NET
// GetFiles(AllDirectories): files of a directory in name order, then subdirectories
// breadth-first.
func Assets(root string, folders []string, sub string) []Asset {
	out, _ := AssetsListed(root, folders, sub)
	return out
}

// AssetsListed is Assets that also says how many folders it listed.
func AssetsListed(root string, folders []string, sub string) (out []Asset, dirs int) {
	return listFiles(root, folders, sub, ".xml")
}

// CodeFiles lists a mod's DLLs: <folder>/Assemblies, plus <folder>/Lunar/Components, where
// Lunar framework mods (Map Preview, Geological Landforms …) keep the code their loader
// DLL loads at run time (log corpus: their stack frames had no owner).
func CodeFiles(root string, folders []string) []Asset {
	return append(Files(root, folders, "Assemblies", ".dll"), Files(root, folders, "Lunar/Components", ".dll")...)
}

// Files is Assets for another extension (".dll" for Assemblies).
func Files(root string, folders []string, sub, ext string) []Asset {
	out, _ := listFiles(root, folders, sub, ext)
	return out
}

func listFiles(root string, folders []string, sub, ext string) (out []Asset, dirs int) {
	seen := map[string]bool{}
	for _, f := range folders {
		queue := []string{filepath.Join(f, sub)}
		for len(queue) > 0 {
			dir := queue[0]
			queue = queue[1:]
			ents, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			dirs++
			sort.Slice(ents, func(i, j int) bool { return strings.ToLower(ents[i].Name()) < strings.ToLower(ents[j].Name()) })
			for _, e := range ents {
				p := filepath.Join(dir, e.Name())
				if e.IsDir() {
					queue = append(queue, p)
					continue
				}
				n := e.Name()
				if !strings.EqualFold(filepath.Ext(n), ext) || strings.HasPrefix(n, ".") {
					continue
				}
				key := strings.ToLower(p[len(f):])
				if !seen[key] {
					seen[key] = true
					out = append(out, Asset{Path: p, Rel: relSlash(root, p)}.listed(e))
				}
			}
		}
	}
	return out, dirs
}

func relSlash(root, p string) string {
	r, err := filepath.Rel(root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(r)
}

// OtherXML lists XML files under any <sub> directory of the mod that are not part of the
// effective content (for `wrong-version-route`).
func OtherXML(root string, folders []string, sub string) []Asset {
	eff := map[string]bool{}
	for _, a := range Assets(root, folders, sub) {
		eff[strings.ToLower(a.Path)] = true
	}
	var out []Asset
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(p), ".xml") {
			return nil
		}
		rel := relSlash(root, p)
		inSub := false
		for _, seg := range strings.Split(rel, "/") {
			if strings.EqualFold(seg, sub) {
				inSub = true
			}
		}
		if inSub && !eff[strings.ToLower(p)] {
			out = append(out, Asset{Path: p, Rel: rel}.listed(d))
		}
		return nil
	})
	return out
}

// DeclaredFolders lists the folders a LoadFolders.xml names for any game version and under
// any condition, as written, each once ("" is the Mod itself).
func DeclaredFolders(loadFoldersXML string) []string {
	seen := map[string]bool{}
	var out []string
	for _, entries := range parseLoadFolders(loadFoldersXML) {
		for _, e := range entries {
			if !seen[e.folder] {
				seen[e.folder] = true
				out = append(out, e.folder)
			}
		}
	}
	sort.Strings(out)
	return out
}

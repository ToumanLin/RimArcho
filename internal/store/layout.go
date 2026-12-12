package store

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
)

// SnapLayout is what each folder of a snapshot holds that the game reads per load folder
// (05 §5.8): the language folders in its Languages/, and whether it has Defs XML or
// assemblies. Snapshots never change (04 §4), so callers may keep it by snapshot ID.
type SnapLayout struct {
	Top  []string                 // the Mod root's folders, as named on disk
	Dirs map[string]*FolderLayout // by folder path from the Mod root, lower case, "/"; "" is the root
	// Links are the packageIds About.xml loads after, requires or loads before, any game
	// version, lower case, without _steam, each once (loadBefore last: a pack that names its
	// Mod only so, GitHub #77); LoadFolders is its LoadFolders.xml verbatim.
	Links       []string
	LoadFolders string
	Kinds       int // snapshot.kinds
}

// FolderLayout is one folder's part of a SnapLayout.
type FolderLayout struct {
	Langs     []string // Languages/<name> folders holding a file, as named on disk
	Defs, DLL bool     // Defs/…/*.xml, Assemblies/*.dll
}

// layoutDepth: Languages, Defs or Assemblies are looked for this many folders below the root
// at most (LoadFolders entries such as 1.6/Mods/<compat> are two deep).
const layoutDepth = 3

// SnapshotLayouts reads the layouts of these snapshots: the declared links of every one, and
// for those whose kinds have Languages the folders, from the stored file lists: the rows
// (Defs and Patches XML, DLLs) and the compressed block (Languages and the rest). The others
// get no Dirs. Nothing reads Mod folders.
func (s *Store) SnapshotLayouts(ids []int64) (map[int64]*SnapLayout, error) {
	out := map[int64]*SnapLayout{}
	err := s.eachSnapshot(snapshotIDsOf(ids), `kinds, decl_blob`, func(r *sql.Rows) error {
		var id int64
		var k int
		var blob string
		if err := r.Scan(&id, &k, &blob); err != nil {
			return err
		}
		l := &SnapLayout{Kinds: k}
		l.Links, l.LoadFolders = declLinks(blob)
		out[id] = l
		return nil
	})
	if err != nil {
		return nil, err
	}
	for id, l := range out {
		if l.Kinds&HasLanguages == 0 {
			continue
		}
		if err := s.readLayout(id, l); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// declLinks: the packageIds a stored declaration loads after, requires or loads before (any
// version), and its LoadFolders.xml.
func declLinks(blob string) (links []string, loadFolders string) {
	type dep struct {
		PackageID string `json:"package_id"`
	}
	var d struct {
		Deps        []dep               `json:"dependencies"`
		DepsBy      map[string][]dep    `json:"dependencies_by_version"`
		After       []string            `json:"load_after"`
		ForceAfter  []string            `json:"force_load_after"`
		AfterBy     map[string][]string `json:"load_after_by_version"`
		Before      []string            `json:"load_before"`
		ForceBefore []string            `json:"force_load_before"`
		BeforeBy    map[string][]string `json:"load_before_by_version"`
		LoadFolders string              `json:"load_folders"`
	}
	if json.Unmarshal([]byte(blob), &d) != nil {
		return nil, ""
	}
	add := func(p string) {
		p = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(p)), "_steam")
		if p != "" && !slices.Contains(links, p) {
			links = append(links, p)
		}
	}
	for _, x := range d.Deps {
		add(x.PackageID)
	}
	for _, k := range versionKeys(d.DepsBy) {
		for _, x := range d.DepsBy[k] {
			add(x.PackageID)
		}
	}
	for _, p := range slices.Concat(d.After, d.ForceAfter) {
		add(p)
	}
	for _, k := range versionKeys(d.AfterBy) {
		for _, p := range d.AfterBy[k] {
			add(p)
		}
	}
	for _, p := range slices.Concat(d.Before, d.ForceBefore) {
		add(p)
	}
	for _, k := range versionKeys(d.BeforeBy) {
		for _, p := range d.BeforeBy[k] {
			add(p)
		}
	}
	return links, d.LoadFolders
}

func versionKeys[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

func snapshotIDsOf(ids []int64) []any {
	seen := map[int64]bool{}
	out := make([]any, 0, len(ids))
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (s *Store) readLayout(id int64, l *SnapLayout) error {
	l.Dirs = map[string]*FolderLayout{}
	rows, err := s.DB.Query(`SELECT rel_path FROM snapshot_file WHERE snapshot_id=?`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var rel string
		if err := rows.Scan(&rel); err != nil {
			rows.Close()
			return err
		}
		l.add(rel)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var data []byte
	switch err := s.DB.QueryRow(`SELECT data FROM snapshot_list WHERE snapshot_id=?`, id).Scan(&data); err {
	case nil:
		return decodeList(data, func(rel string, _ int64) { l.add(rel) })
	case sql.ErrNoRows:
		return nil
	default:
		return err
	}
}

// LayoutOf builds the folder part of a layout from relative paths ("/"-separated), as the
// stored lists give them (tests and measurements).
func LayoutOf(rels []string) *SnapLayout {
	l := &SnapLayout{Dirs: map[string]*FolderLayout{}}
	for _, r := range rels {
		l.add(r)
	}
	return l
}

// add files one path of the snapshot into the layout.
func (l *SnapLayout) add(rel string) {
	parts := strings.Split(rel, "/")
	if len(parts) > 1 && !slices.ContainsFunc(l.Top, func(t string) bool { return strings.EqualFold(t, parts[0]) }) {
		l.Top = append(l.Top, parts[0])
	}
	for i := 0; i <= layoutDepth && i+1 < len(parts); i++ {
		var kind byte
		switch {
		case strings.EqualFold(parts[i], "Languages") && i+2 < len(parts):
			kind = 'l'
		case strings.EqualFold(parts[i], "Defs") && hasSuffixFold(rel, ".xml"):
			kind = 'd'
		case strings.EqualFold(parts[i], "Assemblies") && hasSuffixFold(rel, ".dll"):
			kind = 'a'
		default:
			continue
		}
		dir := strings.ToLower(strings.Join(parts[:i], "/"))
		f := l.Dirs[dir]
		if f == nil {
			f = &FolderLayout{}
			l.Dirs[dir] = f
		}
		switch kind {
		case 'l':
			if !slices.ContainsFunc(f.Langs, func(x string) bool { return strings.EqualFold(x, parts[i+1]) }) {
				f.Langs = append(f.Langs, parts[i+1])
			}
		case 'd':
			f.Defs = true
		case 'a':
			f.DLL = true
		}
		return
	}
}

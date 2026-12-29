package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Reading Mod settings (16 §2.9 "Mod settings", 13 §4): which Mods of the current list have
// settings, and what a settings file stores. Only flat values (on/off, numbers, text) are
// shown as values; lists, dictionaries and nested objects are summarised and stay the game's
// to change. A file stores only values that differ from the Mod's defaults, so a value missing
// from it is not a missing setting.

// ModSettingsList is the current list's Mods that have settings.
type ModSettingsList struct {
	Plan   string // the list's name
	Config string // the Config folder read
	Mods   []ModSettingsMod
	// Recorded is the last recording of every settings window (RecordSettings), nil none yet;
	// Unchecked how many of the list's Mods with code came after it, so that nobody has looked
	// yet whether they have a settings window.
	Recorded  *RecordResult
	Unchecked int
}

// ModSettingsMod is one Mod and its settings files, one per Mod class.
type ModSettingsMod struct {
	Instance  string
	Name      string
	PackageID string
	Folder    string // the folder the game sees it under
	Files     []ModSettingsFile

	// what Labels reads the Mod's Keyed translations from, and what it read
	dir, gameMM, userData string
	keyed                 map[string]string
}

// ModSettingsFile is one Mod class's settings file, or one of the Mod's HugsLib settings
// packs.
type ModSettingsFile struct {
	// Kind is "" for a Config file and SettingsKindHugsLib for a HugsLib pack: Class is then
	// the pack's identifier, File and Path HugsLib's settings file, Exists whether the file
	// stores the pack, and Title its entry in HugsLib's dialog.
	Kind     string
	Class    string    // the Mod class: the file name's last part
	Title    string    // the settings window's title, from Archo Monitor ("" unknown)
	File     string    // name in Config/
	Path     string    // full path
	Exists   bool      // false: the Mod uses its defaults (nothing changed yet)
	Size     int64     // bytes, when it exists
	Modified time.Time // when the file was last written, when it exists
	Seen     time.Time // when Archo Monitor last recorded it (zero: never)
	// Twin is the same settings under the Mod's other folder name, a Workshop Mod's
	// Workshop folder or its _Archo_ link for starts without Steam (09 §3); File and Path
	// are the newer of the two when both exist, which the next start carries over. Set
	// writes both, the other name too when it has no file yet; reset removes both.
	Twin string
	// Window is what the settings window drew when the player last opened it (Archo Monitor);
	// nil when never seen.
	Window *SeenSettingsWindow
	// WindowOld: the Mod's code is another build than the one that drew Window. Its settings
	// may well be the same, so this is a note, never a warning.
	WindowOld bool
	// codeNow is the installed build (codeStamp), when WindowOld.
	codeNow string
	// HugsLib is Archo Monitor's record of a HugsLib pack (titles, defaults); nil when never
	// recorded.
	HugsLib *SeenHugsLibPack
}

// WindowOutdated: a value may have changed since the settings window was recorded, so the
// window's values may be out of date (16 §2.9). Closing the window writes the file again
// (Dialog_ModSettings.PreClose → Mod.WriteSettings), so its time says nothing; Archo
// Monitor records the file's hash as the window opened, and the file is compared with it. A
// file the game rewrites with the same values has the same bytes. Without a recorded hash,
// with no file as the window opened, or with no file now, it is false.
func (f *ModSettingsFile) WindowOutdated() bool {
	if f.Window == nil || !f.Exists {
		return false
	}
	switch h := f.Window.FileHash; {
	case h == "" || h == "none":
		// no hash, or no file as the window opened: closing the window writes the file
		// whether or not a value changed, so a file that appeared since proves nothing
		return false
	default:
		b, err := os.ReadFile(f.Path)
		if err != nil {
			return false
		}
		sum := sha256.Sum256(b)
		return !strings.EqualFold(h, "sha256:"+hex.EncodeToString(sum[:]))
	}
}

// Key names f among its Mod's files: the Mod class, or "hugslib:" and the pack's identifier.
func (f *ModSettingsFile) Key() string {
	if f.Kind == SettingsKindHugsLib {
		return "hugslib:" + f.Class
	}
	return f.Class
}

// Read reads what f stores.
func (f *ModSettingsFile) Read() (*SettingsContent, error) {
	if f.Kind == SettingsKindHugsLib {
		return readHugsLibPack(f.Path, f.Class)
	}
	return ReadSettingsFile(f.Path)
}

// SettingValue is one value stored in a settings file.
type SettingValue struct {
	Key   string
	Kind  string // bool, number, text; list, map, object, null, empty (read-only)
	Value string // the stored text, for bool, number and text
	Items int    // entries of a list, map or object
}

// Simple reports whether RimArcho can show the value as a value (on/off, number, text).
func (v SettingValue) Simple() bool {
	return v.Kind == "bool" || v.Kind == "number" || v.Kind == "text"
}

// SettingsContent is what a settings file stores.
type SettingsContent struct {
	Class  string // the ModSettings Class attribute (the settings type)
	Values []SettingValue
	Simple bool // every stored value is on/off, a number or text
}

// settingsValuesMax bounds the values read from one file.
const settingsValuesMax = 5000

// ReadSettingsFile reads a standard settings file (<SettingsBlock><ModSettings>…).
func ReadSettingsFile(path string) (*SettingsContent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseSettings(io.LimitReader(f, 64<<20))
}

func parseSettings(r io.Reader) (*SettingsContent, error) {
	d := xml.NewDecoder(r)
	d.Strict = false
	out := &SettingsContent{Simple: true}
	depth := 0
	var cur *SettingValue
	var text strings.Builder
	var c childCount
	root := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch depth {
			case 1:
				if t.Name.Local != "SettingsBlock" {
					return nil, fmt.Errorf("not a settings file: root is <%s>", t.Name.Local)
				}
			case 2:
				if t.Name.Local == "ModSettings" {
					root = true
					out.Class = attr(t, "Class")
				}
			case 3:
				if root && len(out.Values) < settingsValuesMax {
					cur = &SettingValue{Key: t.Name.Local}
					if strings.EqualFold(attr(t, "IsNull"), "true") {
						cur.Kind = "null"
					}
					text.Reset()
					c = childCount{}
				}
			case 4:
				if cur != nil {
					c.kids++
					switch t.Name.Local {
					case "li":
						c.lis++
					case "keys":
						c.keys, c.inKeys = true, true
					case "values":
						c.values = true
					}
				}
			case 5:
				if cur != nil && c.inKeys && t.Name.Local == "li" {
					c.keyItems++
				}
			}
		case xml.EndElement:
			if depth == 4 && t.Name.Local == "keys" {
				c.inKeys = false
			}
			if depth == 3 && cur != nil {
				classifySetting(cur, text.String(), c)
				if !cur.Simple() {
					out.Simple = false
				}
				out.Values = append(out.Values, *cur)
				cur = nil
			}
			depth--
		case xml.CharData:
			if depth == 3 && cur != nil {
				text.Write(t)
			}
		}
	}
	if !root {
		return nil, errors.New("not a settings file: no <ModSettings>")
	}
	return out, nil
}

// childCount is what a value's element holds: Scribe writes a list as <li> items and a
// dictionary as <keys> and <values> lists (16 §2.9).
type childCount struct {
	kids, lis, keyItems  int
	keys, values, inKeys bool
}

func classifySetting(v *SettingValue, text string, c childCount) {
	switch {
	case v.Kind == "null":
	case c.kids == 0 && strings.TrimSpace(text) == "":
		// <X /> is an empty list as well as an empty text: Scribe writes both so. Writing text
		// into a list breaks the Mod's settings on load (VM round 2026-11-05: XML Extensions'
		// PinnedMods), so it is read-only.
		v.Kind = "empty"
	case c.kids == 0:
		s := strings.TrimSpace(text)
		v.Value = s
		switch {
		case strings.EqualFold(s, "true") || strings.EqualFold(s, "false"):
			v.Kind = "bool"
		case isNumber(s):
			v.Kind = "number"
		default:
			v.Kind = "text"
		}
	case c.lis == c.kids:
		v.Kind, v.Items = "list", c.lis
	case c.kids == 2 && c.keys && c.values:
		v.Kind, v.Items = "map", c.keyItems
	default:
		v.Kind, v.Items = "object", c.kids
	}
}

func isNumber(s string) bool {
	if s == "" || strings.ContainsAny(s, "nNiI") { // NaN, Inf: text, as a person reads them
		return false
	}
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// ModSettings lists the current list's Mods that have settings: those Archo Monitor saw
// with a settings window or stored settings, and those with a settings file under the folder
// the game sees them under.
func (a *App) ModSettings() (*ModSettingsList, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	root := st.Ix.Env.UserDataRoot
	if root == "" {
		return nil, errors.New("the Game Config has no user data directory; set one with archo env set --user-data <dir>")
	}
	out := &ModSettingsList{Plan: PlanRef(st.Plan), Config: filepath.Join(root, "Config")}
	var listed []string
	for _, en := range st.List {
		listed = append(listed, st.Reg.Folder(en.Instance))
	}
	r := a.settingsReader(st.Ix, st.Aliases, listed)
	for _, en := range st.List {
		m := st.Ix.ByID[en.Instance]
		if m == nil || m.Kind == source.Official || m.PackageID == "" || !st.Reg.Loadable(m.ID) {
			continue
		}
		if sm := r.of(m, st.Reg.Folder(m.ID)); len(sm.Files) > 0 {
			out.Mods = append(out.Mods, sm)
		}
	}
	sort.SliceStable(out.Mods, func(i, j int) bool { return strings.ToLower(out.Mods[i].Name) < strings.ToLower(out.Mods[j].Name) })
	if out.Recorded = a.LastRecording(st.Ix.Env.ID); out.Recorded != nil {
		out.Unchecked = uncheckedMods(st, r.seen, out.Recorded.Checked)
	}
	return out, nil
}

// ModSettingsOf is one Mod's settings under the folder the game sees it under (another
// tool's link to it, else its deployment name), whether or not the current list uses it. It
// reads the index only: unlike Loadout, it never takes in an outside change of the list.
func (a *App) ModSettingsOf(m *store.Mod) (*ModSettingsMod, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	if ix.Env.UserDataRoot == "" {
		return nil, errors.New("the Game Config has no user data directory; set one with archo env set --user-data <dir>")
	}
	aliases, err := a.Store.AllAliases(ix.Env.GameID)
	if err != nil {
		return nil, err
	}
	folder := ""
	for _, c := range Candidates(ix, aliases) {
		if c.ID == m.ID {
			folder = c.Folder
		}
	}
	if folder == "" && !gameVisible(m.Kind) {
		folder = DeployName(m)
	}
	sm := a.settingsReader(ix, aliases, []string{folder}).of(m, folder)
	return &sm, nil
}

// settingsReader holds what finding a Mod's settings files reads once: the Config folder's
// files, HugsLib's settings file and Archo Monitor's records.
type settingsReader struct {
	ix       *Index
	cfg      string
	seen     []SeenSettingsFile
	windows  []SeenSettingsWindow
	files    map[string]map[string]settingsFileInfo // stem → class → file
	hugsPath string
	hugs     []SeenHugsLibPack
	hugsFile map[string]*hugsStored // lower-case pack id → stored
	hugsErr  error
}

// settingsReader reads ix's environment's Config folder; folders are those asked about.
func (a *App) settingsReader(ix *Index, aliases map[string][]store.Alias, folders []string) *settingsReader {
	root := ix.Env.UserDataRoot
	ms := a.monitorSeen(root)
	r := &settingsReader{ix: ix, cfg: filepath.Join(root, "Config"), seen: ms.Files, windows: ms.Windows,
		hugsPath: filepath.Join(root, HugsLibSettingsFile), hugs: ms.HugsLib}
	r.hugsFile, r.hugsErr = readHugsLibFile(r.hugsPath) // unreadable: packs are listed from the record alone
	known := settingsFolders(ix, aliases)
	addSeenFolders(known, r.seen)
	stems := map[string]bool{}
	for _, f := range append(allFolders(known), folders...) {
		if f != "" {
			stems[strings.ToLower(settingsStem(f))] = true
		}
	}
	r.files = readSettingsFiles(r.cfg, stems)
	return r
}

func (r *settingsReader) of(m *store.Mod, folder string) ModSettingsMod {
	sm := ModSettingsMod{Instance: m.ID, Name: m.DisplayName(), PackageID: strings.ToLower(m.PackageID), Folder: folder}
	if folder == "" {
		return sm
	}
	sm.keyedSource(r.ix.ModDir(m), r.ix.Env.GameVersion, r.ix.Env.UserDataRoot)
	pkg := packageBase(sm.PackageID)
	// the files are named after the game's identifier: the folder, or 1.7's folder and package
	id := folder
	byClass := map[string]*ModSettingsFile{}
	var order []string
	add := func(class string) *ModSettingsFile {
		k := strings.ToLower(class)
		if f := byClass[k]; f != nil {
			return f
		}
		f := &ModSettingsFile{Class: class, File: SettingsFile(id, class)}
		byClass[k] = f
		order = append(order, k)
		return f
	}
	// Archo Monitor's records of this package: the window title, from this folder's record
	// when there is one, else the newest.
	for _, s := range r.seen {
		if packageBase(strings.ToLower(s.PackageID)) != pkg || s.Title == "" && !s.Stored {
			continue
		}
		f := add(s.Class)
		here := strings.EqualFold(s.Folder, folder)
		if s.Seen.After(f.Seen) || here {
			if here || f.Title == "" || s.Title != "" {
				f.Title = s.Title
			}
			f.Seen = s.Seen
		}
	}
	twin := settingsTwin(m, folder)
	for _, fi := range r.files[strings.ToLower(settingsStem(id))] {
		add(fi.class)
	}
	if twin != "" {
		for _, fi := range r.files[strings.ToLower(settingsStem(twin))] {
			add(fi.class)
		}
	}
	// a window the player opened: its class has settings even before Monitor's record of it
	for i := range r.windows {
		w := &r.windows[i]
		if packageBase(strings.ToLower(w.PackageID)) != pkg {
			continue
		}
		f := add(w.Class)
		f.Window = labelsLevel(onlyShown(w))
		if code := modCode(r.ix, m); w.Code != "" && oldCode(code, w.Code) {
			f.WindowOld, f.codeNow = true, codeStamp(code)
		}
		if f.Title == "" {
			f.Title = w.Title
		}
	}
	sort.Strings(order)
	for _, k := range order {
		f := byClass[k]
		f.Path = filepath.Join(r.cfg, f.File)
		if fi, err := os.Stat(f.Path); err == nil && fi.Mode().IsRegular() {
			f.Exists, f.Size, f.Modified = true, fi.Size(), fi.ModTime()
		}
		if twin != "" {
			name := SettingsFile(twin, f.Class)
			p := filepath.Join(r.cfg, name)
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
				if !f.Exists || fi.ModTime().After(f.Modified) {
					if f.Exists {
						f.Twin = f.Path
					}
					f.File, f.Path, f.Exists, f.Size, f.Modified = name, p, true, fi.Size(), fi.ModTime()
				} else {
					f.Twin = p
				}
			} else if os.IsNotExist(err) {
				f.Twin = p // a change goes to both names: the other is written too (16 §2.9)
			}
		}
		sm.Files = append(sm.Files, *f)
	}
	sm.Files = append(sm.Files, r.packsOf(pkg)...)
	return sm
}

// packsOf is package pkg's HugsLib packs: those Archo Monitor recorded as its, and the one
// the file stores under its package id (HugsLib's default identifier).
func (r *settingsReader) packsOf(pkg string) []ModSettingsFile {
	var out []ModSettingsFile
	add := func(id string) *ModSettingsFile {
		for i := range out {
			if strings.EqualFold(out[i].Class, id) {
				return &out[i]
			}
		}
		f := ModSettingsFile{Kind: SettingsKindHugsLib, Class: id, File: HugsLibSettingsFile, Path: r.hugsPath}
		if st := r.hugsFile[strings.ToLower(id)]; st != nil {
			f.Class, f.Exists = st.ID, true
		}
		out = append(out, f)
		return &out[len(out)-1]
	}
	for i := range r.hugs {
		p := &r.hugs[i]
		if p.PackageID == "" || packageBase(strings.ToLower(p.PackageID)) != pkg {
			continue
		}
		f := add(p.ID)
		f.HugsLib, f.Title, f.Seen = p, p.Title, p.Seen
	}
	for id, st := range r.hugsFile {
		if packageBase(id) == pkg {
			add(st.ID)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Class) < strings.ToLower(out[j].Class) })
	return out
}

// StoredSettingsOf is how many values m's settings store, and whether it has any: its
// Config files under the folder the game sees it under (st's registry) and the HugsLib pack
// under its package id. No Archo Monitor record is read, so a detail can ask on every cursor
// move (16 §4.1).
func StoredSettingsOf(st *LoadoutState, m *store.Mod) (n int, ok bool) {
	paths := settingsFilesOf(st, m)
	for _, p := range paths {
		if sc, err := ReadSettingsFile(p); err == nil {
			n += len(sc.Values)
		}
	}
	ok = len(paths) > 0
	if root := st.Ix.Env.UserDataRoot; root != "" && m.PackageID != "" && st.Reg.Folder(m.ID) != "" {
		packs, _ := readHugsLibFile(filepath.Join(root, HugsLibSettingsFile))
		pkg := packageBase(strings.ToLower(m.PackageID))
		for id, p := range packs {
			if packageBase(id) == pkg {
				n += len(p.Values)
				ok = true
			}
		}
	}
	return n, ok
}

// ModsWithSettings is the Mods whose stored settings the Mod options page shows (GitHub
// #112): those with a Config file under the folder the game sees them under, and of the
// current list also those with a HugsLib pack. The Config folder and the packs are read
// once for every Mod. As in StoredSettingsOf, no Archo Monitor record is read.
func ModsWithSettings(st *LoadoutState) map[string]bool {
	out := map[string]bool{}
	root := st.Ix.Env.UserDataRoot
	if root == "" {
		return out
	}
	stems := map[string]bool{}
	for _, f := range allFolders(settingsFolders(st.Ix, st.Aliases)) {
		stems[strings.ToLower(settingsStem(f))] = true
	}
	type seen struct{ stem, twin string }
	mods := map[string]seen{}
	for _, m := range st.Ix.Mods {
		folder := st.Reg.Folder(m.ID)
		if folder == "" || m.Kind == source.Official || m.PackageID == "" {
			continue
		}
		s := seen{stem: strings.ToLower(settingsStem(folder))}
		stems[s.stem] = true
		if twin := settingsTwin(m, folder); twin != "" {
			s.twin = strings.ToLower(settingsStem(twin))
		}
		mods[m.ID] = s
	}
	files := readSettingsFiles(filepath.Join(root, "Config"), stems)
	for id, s := range mods {
		if len(files[s.stem]) > 0 || s.twin != "" && len(files[s.twin]) > 0 {
			out[id] = true
		}
	}
	packs, _ := readHugsLibFile(filepath.Join(root, HugsLibSettingsFile))
	if len(packs) == 0 {
		return out
	}
	hugs := map[string]bool{}
	for id := range packs {
		hugs[packageBase(id)] = true
	}
	for _, en := range st.List {
		if m := st.Ix.ByID[en.Instance]; m != nil && mods[m.ID] != (seen{}) && hugs[packageBase(strings.ToLower(m.PackageID))] {
			out[m.ID] = true
		}
	}
	return out
}

// settingsFilesOf is the paths of m's Config files under the folder the game sees it under;
// nil when the game does not see m or there are none.
func settingsFilesOf(st *LoadoutState, m *store.Mod) []string {
	folder, root := st.Reg.Folder(m.ID), st.Ix.Env.UserDataRoot
	if folder == "" || root == "" {
		return nil
	}
	stem := strings.ToLower(settingsStem(folder))
	stems := map[string]bool{stem: true}
	for _, f := range allFolders(settingsFolders(st.Ix, st.Aliases)) {
		stems[strings.ToLower(settingsStem(f))] = true
	}
	files := readSettingsFiles(filepath.Join(root, "Config"), stems)
	newest := map[string]settingsFileInfo{} // class → the newer of the two names' files
	for class, fi := range files[stem] {
		newest[class] = fi
	}
	if twin := settingsTwin(m, folder); twin != "" {
		for class, fi := range files[strings.ToLower(settingsStem(twin))] {
			if cur, ok := newest[class]; !ok || fi.mod.After(cur.mod) {
				newest[class] = fi
			}
		}
	}
	var paths []string
	for _, fi := range newest {
		paths = append(paths, filepath.Join(fi.dir, fi.name))
	}
	sort.Strings(paths)
	return paths
}

// settingsTwin is the other folder name the game sees m under when folder is one of a
// Workshop Mod's two: its Workshop folder with Steam, its _Archo_ link without (09 §3).
// Both names' settings files are the Mod's. "" for any other Mod or folder.
func settingsTwin(m *store.Mod, folder string) string {
	if m == nil || m.Kind != source.Workshop || folder == "" {
		return ""
	}
	switch link := DeployName(m); {
	case strings.EqualFold(folder, m.Rel):
		return link
	case strings.EqualFold(folder, link):
		return m.Rel
	}
	return ""
}

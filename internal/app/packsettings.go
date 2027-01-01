package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ToumanLin/RimArcho/internal/fileop"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Mod settings that travel (10 §1 "settings", 07 §7.3): a pack carries its author's Mod
// settings by default, and a RimArcho list may carry them when the player asks. They are
// kept by package and settings class, not by file name: the game names a settings file
// after the folder it sees the Mod under (09 §3), which is different on the receiving side,
// so each file is written under the folder the Mod has there. Files some Mods keep beside
// these travel for the Mods where that is known to be right (ownsettings.go). Values that look
// like keys, tokens or passwords are emptied. Game settings (Prefs.xml, KeyPrefs.xml…) never
// travel.

// PackSettings is the Mod settings a manifest carries.
type PackSettings struct {
	Files   []PackSettingsFile `json:"files,omitempty"`
	HugsLib []PackHugsLib      `json:"hugslib,omitempty"`
	// Own: files Mods keep for themselves. An older RimArcho ignores both fields.
	Own []PackOwnFile `json:"own,omitempty"`
	// Unreadable names only the Mod and class or shared file, never local paths or values.
	Unreadable []string `json:"unreadable,omitempty"`
	// Left names the Mods with settings in files of their own that are not carried.
	Left []string `json:"left,omitempty"`
	// Cleared names the Mods with a key, a token or a password left empty here.
	Cleared []string `json:"cleared,omitempty"`
}

// A list with no readable settings can still explain what was left out.
func (s *PackSettings) hasReport() bool {
	return s != nil && (len(s.Unreadable) > 0 || len(s.Left) > 0 || len(s.Cleared) > 0)
}

// ReadWarning names the settings missing from a shared list or pack.
func (s *PackSettings) ReadWarning() string {
	if s == nil || len(s.Unreadable) == 0 {
		return ""
	}
	return fmt.Sprintf("Could not read settings: %s", strings.Join(s.Unreadable, ", "))
}

// clear notes a Mod whose secret was left empty.
func (s *PackSettings) clear(name string) {
	if len(s.Cleared) == 0 || s.Cleared[len(s.Cleared)-1] != name {
		s.Cleared = append(s.Cleared, name)
	}
}

// PackSettingsFile is one Config/Mod_<folder>_<class>.xml, its folder left out.
type PackSettingsFile struct {
	PackageID string    `json:"package_id"`
	Name      string    `json:"name,omitempty"` // the Mod's name, for previews
	Class     string    `json:"class"`
	Modified  time.Time `json:"modified,omitzero"`
	XML       string    `json:"xml"`
}

// PackHugsLib is one settings pack of HugsLib/ModSettings.xml: its element as HugsLib
// wrote it.
type PackHugsLib struct {
	PackageID string `json:"package_id"`
	Name      string `json:"name,omitempty"`
	ID        string `json:"id"`
	XML       string `json:"xml"`
}

// Limits on what a manifest carries: settings files are a few KB; anything far larger is
// not a settings file a player tuned.
const (
	settingsFileMax  = 4 << 20
	settingsTotalMax = 32 << 20
)

// Empty: nothing carried.
func (s *PackSettings) Empty() bool {
	if s == nil {
		return true
	}
	for _, f := range s.Own {
		if f.known() {
			return false
		}
	}
	return len(s.Files) == 0 && len(s.HugsLib) == 0
}

// Mods is how many Mods have settings in s.
func (s *PackSettings) Mods() int {
	if s == nil {
		return 0
	}
	seen := map[string]bool{}
	for _, f := range s.Files {
		seen[packageBase(strings.ToLower(f.PackageID))] = true
	}
	for _, h := range s.HugsLib {
		seen[packageBase(strings.ToLower(h.PackageID))] = true
	}
	for _, f := range s.Own {
		if f.known() {
			seen[packageBase(strings.ToLower(f.PackageID))] = true
		}
	}
	return len(seen)
}

// check refuses a manifest whose settings could not be written as files: a class that is
// not part of a file name, an element that is not one XML element.
func (s *PackSettings) check() error {
	if s == nil {
		return nil
	}
	total := 0
	for _, f := range s.Files {
		total += len(f.XML)
		if f.PackageID == "" || f.Class == "" || strings.ContainsAny(f.Class, `/\.`) || sanitizeFilename(f.Class) != f.Class {
			return fmt.Errorf("settings of %s: invalid class %q", f.PackageID, f.Class)
		}
		if len(f.XML) > settingsFileMax || !utf8.ValidString(f.XML) {
			return fmt.Errorf("settings of %s (%s): not a settings file", f.PackageID, f.Class)
		}
	}
	for _, h := range s.HugsLib {
		total += len(h.XML)
		doc, err := scanSettingsXML([]byte(h.XML))
		if h.PackageID == "" || h.ID == "" || err != nil || doc.roots != 1 || !strings.EqualFold(doc.root, h.ID) || len(h.XML) > settingsFileMax {
			return fmt.Errorf("HugsLib settings of %s: not one <%s> element", h.PackageID, h.ID)
		}
	}
	for _, f := range s.Own {
		total += len(f.Text)
		if err := f.check(); err != nil {
			return err
		}
	}
	if total > settingsTotalMax {
		return errors.New("the settings it carries exceed 32 MB")
	}
	return nil
}

// collectSettings is the Mod settings of st's list: each loadable Mod's Config files under
// the folder the game sees it under, and its HugsLib packs.
func (a *App) collectSettings(st *LoadoutState) *PackSettings {
	out := &PackSettings{}
	root := st.Ix.Env.UserDataRoot
	if root == "" {
		return out
	}
	var listed []string
	for _, en := range st.List {
		listed = append(listed, st.Reg.Folder(en.Instance))
	}
	r := a.settingsReader(st.Ix, st.Aliases, listed)
	if r.hugsErr != nil {
		// Without a readable index even the names of unrecorded HugsLib packs are unknown.
		out.Unreadable = append(out.Unreadable, filepath.ToSlash(HugsLibSettingsFile))
	}
	var hugs []byte
	var hdoc *xmlDoc
	hugsRead := false
	total := 0
	own := &ownReader{root: root}
	for _, en := range st.List {
		m := st.Ix.ByID[en.Instance]
		if m == nil || m.Kind == source.Official || m.PackageID == "" || !st.Reg.Loadable(m.ID) {
			continue
		}
		pkg := strings.ToLower(m.PackageID)
		sm := r.of(m, st.Reg.Folder(m.ID))
		out.collectOwn(own, pkg, sm.Name, &total)
		for _, f := range sm.Files {
			if !f.Exists {
				if f.Kind == SettingsKindHugsLib && r.hugsErr != nil {
					out.Unreadable = append(out.Unreadable, sm.Name+" (HugsLib "+f.Class+")")
				}
				continue
			}
			if f.Kind == SettingsKindHugsLib {
				if !hugsRead {
					hugsRead = true
					if b, err := os.ReadFile(f.Path); err == nil {
						if d, err := scanSettingsXML(b); err == nil {
							hugs, hdoc = b, d
						}
					}
				}
				if hdoc == nil {
					out.Unreadable = append(out.Unreadable, sm.Name+" (HugsLib "+f.Class+")")
					continue
				}
				for _, b := range hdoc.boxes {
					if strings.EqualFold(b.name, f.Class) && total+(b.span.end-b.span.start) <= settingsTotalMax {
						whole := string(hugs[b.span.start:b.span.end])
						x, _ := withoutSecrets(whole)
						if x != whole {
							out.clear(sm.Name)
						}
						total += len(x)
						out.HugsLib = append(out.HugsLib, PackHugsLib{PackageID: pkg, Name: sm.Name, ID: b.name, XML: x})
						break
					}
				}
				continue
			}
			if ownPath("Config/" + f.File) {
				continue // the Mod's own file, taken above
			}
			if f.Size > settingsFileMax || total+int(f.Size) > settingsTotalMax {
				continue
			}
			b, err := os.ReadFile(f.Path)
			if err != nil || !utf8.Valid(b) {
				out.Unreadable = append(out.Unreadable, sm.Name+" ("+f.Class+")")
				continue
			}
			text, ok := withoutSecrets(string(b))
			if text != string(b) {
				out.clear(sm.Name)
			}
			if !ok {
				continue
			}
			total += len(text)
			out.Files = append(out.Files, PackSettingsFile{PackageID: pkg, Name: sm.Name, Class: f.Class, Modified: f.Modified.UTC(), XML: text})
		}
	}
	return out
}

// writeNewFile writes data to dst (absent) through a temporary file.
func writeNewFile(dst string, data []byte, mod time.Time) error {
	if err := fileop.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".rimarcho-tmp"
	if err := fileop.WriteFile(tmp, data, 0o644); err != nil {
		fileop.Remove(tmp)
		return err
	}
	if !mod.IsZero() {
		_ = os.Chtimes(tmp, mod, mod)
	}
	if _, err := os.Lstat(dst); err == nil {
		fileop.Remove(tmp)
		return fmt.Errorf("%s appeared meanwhile; left as it is", filepath.Base(dst))
	}
	if err := fileop.Rename(tmp, dst); err != nil {
		fileop.Remove(tmp)
		return err
	}
	return nil
}

// putHugsLibPack puts elem (one HugsLib pack element named id) into HugsLib's settings file
// raw (nil: none yet). An existing pack of that id is replaced only with replace; changed
// says whether raw changed.
func putHugsLibPack(raw []byte, id, elem string, replace bool) (out []byte, changed bool, err error) {
	if raw == nil {
		return []byte("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<settings>\n  " + elem + "\n</settings>\n"), true, nil
	}
	doc, err := scanSettingsXML(raw)
	if err != nil {
		return nil, false, err
	}
	if doc.root != "settings" {
		return nil, false, errors.New("not HugsLib's settings file: root is <" + doc.root + ">")
	}
	for _, b := range doc.boxes {
		if strings.EqualFold(b.name, id) {
			if !replace || string(raw[b.span.start:b.span.end]) == elem {
				return raw, false, nil
			}
			return splice(raw, b.span.start, b.span.end, elem), true, nil
		}
	}
	nl := "\n"
	if bytes.Contains(raw, []byte("\r\n")) {
		nl = "\r\n"
	}
	rootIndent := indentOf(raw, doc.span.start)
	packIndent := rootIndent + "  "
	if len(doc.boxes) > 0 {
		last := doc.boxes[len(doc.boxes)-1]
		if in := indentOf(raw, doc.boxes[0].span.start); in != "" {
			packIndent = in
		}
		return splice(raw, last.span.end, last.span.end, nl+packIndent+elem), true, nil
	}
	if doc.span.selfClosing() {
		return splice(raw, doc.span.start, doc.span.end, "<"+doc.root+">"+nl+packIndent+elem+nl+rootIndent+"</"+doc.root+">"), true, nil
	}
	return splice(raw, doc.span.openEnd, doc.span.closeStart, nl+packIndent+elem+nl+rootIndent), true, nil
}

// hugsLibHas: raw (HugsLib's settings file) has a pack of id; same: with exactly elem.
func hugsLibHas(raw []byte, id, elem string) (has, same bool) {
	if raw == nil {
		return false, false
	}
	doc, err := scanSettingsXML(raw)
	if err != nil {
		return false, false
	}
	for _, b := range doc.boxes {
		if strings.EqualFold(b.name, id) {
			return true, string(raw[b.span.start:b.span.end]) == elem
		}
	}
	return false, false
}

// seedPackSettings writes a pack's settings into its user data for the folders this run
// gives its Mods (folderOf: package → folder): files that are missing only, never
// replacing one, so the player's later changes stay. dryRun lists them.
func seedPackSettings(s *PackSettings, folderOf map[string]string, userData string, dryRun bool) []SettingsCarry {
	if s.Empty() {
		return nil
	}
	var out []SettingsCarry
	cfg := filepath.Join(userData, "Config")
	for _, f := range s.Files {
		folder := folderOf[packageBase(strings.ToLower(f.PackageID))]
		if folder == "" {
			continue
		}
		to := SettingsFile(folder, f.Class)
		dst := filepath.Join(cfg, to)
		if _, err := os.Lstat(dst); err == nil {
			continue
		}
		c := SettingsCarry{Mod: f.Name, From: packSettingsFrom, To: to}
		if !dryRun {
			if err := writeNewFile(dst, []byte(f.XML), f.Modified); err != nil {
				c.Err = err.Error()
			}
		}
		out = append(out, c)
	}
	out = append(out, seedOwn(s, folderOf, userData, dryRun)...)
	if len(s.HugsLib) == 0 {
		return out
	}
	path := filepath.Join(userData, HugsLibSettingsFile)
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return append(out, SettingsCarry{Mod: "HugsLib", From: packSettingsFrom, To: filepath.ToSlash(HugsLibSettingsFile), Err: err.Error()})
	}
	if err != nil {
		raw = nil
	}
	cur := raw
	var names []string
	for _, h := range s.HugsLib {
		if folderOf[packageBase(strings.ToLower(h.PackageID))] == "" {
			continue
		}
		next, changed, err := putHugsLibPack(cur, h.ID, h.XML, false)
		if err != nil {
			return append(out, SettingsCarry{Mod: h.Name, From: packSettingsFrom, To: filepath.ToSlash(HugsLibSettingsFile), Err: err.Error()})
		}
		if changed {
			cur = next
			names = append(names, h.Name)
		}
	}
	if len(names) == 0 {
		return out
	}
	c := SettingsCarry{Mod: strings.Join(names, ", "), From: packSettingsFrom, To: filepath.ToSlash(HugsLibSettingsFile)}
	if !dryRun {
		if err := writeReplace(path, cur); err != nil {
			c.Err = err.Error()
		}
	}
	return append(out, c)
}

// writeReplace writes data to path through a temporary file and a rename.
func writeReplace(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".rimarcho-tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// ---- a list's settings (07 §7.3 "apply settings") ----

// ListSettingsFile is one file "apply settings" writes or keeps.
type ListSettingsFile struct {
	Class   string `json:"class"`
	To      string `json:"to"` // the file name here (HugsLib/ModSettings.xml for a HugsLib pack)
	HugsLib bool   `json:"hugslib,omitempty"`
	Exists  bool   `json:"exists,omitempty"` // a file (or HugsLib pack) is here already
	Same    bool   `json:"same,omitempty"`   // with the same content: nothing to do
	Write   bool   `json:"write,omitempty"`  // it is (or would be) written
	// Own: a file the Mod keeps for itself, To its path below the save data root; Entry: the
	// Mod's entry of a file several Mods share.
	Own   bool   `json:"own,omitempty"`
	Entry bool   `json:"entry,omitempty"`
	Why   string `json:"why,omitempty"` // why it is not written though the list has it
	Err   string `json:"error,omitempty"`
}

// ListSettingsMod is one Mod of the list's settings.
type ListSettingsMod struct {
	Mod       string             `json:"mod"`
	PackageID string             `json:"package"`
	Instance  string             `json:"instance,omitempty"`
	Missing   bool               `json:"missing,omitempty"` // not installed here: skipped
	Files     []ListSettingsFile `json:"files"`
}

// ListSettingsPlan is ApplyListSettings' preview or result.
type ListSettingsPlan struct {
	Config  string            `json:"config"`
	DryRun  bool              `json:"dryRun"`
	Replace bool              `json:"replace"`
	Mods    []ListSettingsMod `json:"mods"`
	// Left names the Mods whose settings in files of their own the list does not carry, Cleared
	// those whose keys and passwords it leaves empty.
	Left    []string `json:"left,omitempty"`
	Cleared []string `json:"cleared,omitempty"`
}

// Writes counts the files written (or to write).
func (p *ListSettingsPlan) Writes() (n int) {
	for _, m := range p.Mods {
		for _, f := range m.Files {
			if f.Write && f.Err == "" {
				n++
			}
		}
	}
	return n
}

// ApplyListSettings writes a list's settings into the current Game Config for the Mods
// installed here (the current list's copy first), each under the folder the game sees it
// under here. mods narrows it to
// those package IDs (none: all). A file that is here already is kept unless replace; one
// replaced goes to the recycle bin first (02 §1, §3), and for a HugsLib pack the whole
// HugsLib file does. Refused while a game runs; dryRun only plans.
func (a *App) ApplyListSettings(s *PackSettings, mods []string, replace, dryRun bool) (*ListSettingsPlan, error) {
	if s.Empty() {
		return nil, errors.New("The list has no Mod options.")
	}
	if err := s.check(); err != nil {
		return nil, err
	}
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	root := st.Ix.Env.UserDataRoot
	if root == "" {
		return nil, errors.New("the Game Config has no user data directory; set one with archo env set --user-data <dir>")
	}
	cfg := filepath.Join(root, "Config")
	want := map[string]bool{}
	for _, m := range mods {
		if m = strings.TrimSpace(m); m != "" {
			want[packageBase(strings.ToLower(m))] = true
		}
	}
	lp := &listSettingsPlanner{plan: &ListSettingsPlan{Config: cfg, DryRun: dryRun, Replace: replace, Left: s.Left, Cleared: s.Cleared}, inList: listSettingsTargets(st), byPkg: map[string]int{}, want: want}
	plan := lp.plan
	lp.planFiles(s, cfg, replace)
	hugsPath := filepath.Join(root, HugsLibSettingsFile)
	hugs, herr := os.ReadFile(hugsPath)
	if herr != nil {
		hugs = nil
	}
	lp.planHugsLib(s, hugs, replace)
	lp.planOwn(s, root, replace)
	sort.SliceStable(plan.Mods, func(i, j int) bool { return strings.ToLower(plan.Mods[i].Mod) < strings.ToLower(plan.Mods[j].Mod) })
	if dryRun || plan.Writes() == 0 {
		return plan, nil
	}
	if err := a.settingsGameClosed(); err != nil {
		return nil, err
	}
	a.writeOwn(plan, s, root)
	cur, hugsFiles := a.writeListSettings(plan, s, cfg, hugs)
	if len(hugsFiles) > 0 {
		fail := func(err error) {
			for _, lf := range hugsFiles {
				lf.Err = err.Error()
			}
		}
		if hugs != nil {
			// the whole file goes to the recycle bin first: it holds other Mods' settings too
			if err := a.ToTrash(hugsPath); err != nil {
				fail(err)
				return plan, nil
			}
		}
		if err := writeReplace(hugsPath, cur); err != nil {
			fail(err)
		}
	}
	return plan, nil
}

// listSettingsTarget is the copy of a package whose settings a list's settings go to.
// listSettingsTarget's folder is the identifier the game names the Mod's files after (settingsID).
// twin is the Mod's other folder name (settingsTwin), "" when it has none.
type listSettingsTarget struct{ id, name, folder, twin string }

// listSettingsTargets is, per package, the current list's copy, else an installed one the
// game can load (the list may have been imported as a new list, not the one in the game yet).
func listSettingsTargets(st *LoadoutState) map[string]listSettingsTarget {
	inList := map[string]listSettingsTarget{}
	add := func(m *store.Mod) {
		if m == nil || m.Kind == source.Official || m.PackageID == "" || m.Status != identity.Live || !st.Reg.Loadable(m.ID) {
			return
		}
		pkg := packageBase(strings.ToLower(m.PackageID))
		if _, ok := inList[pkg]; !ok {
			folder := st.Reg.Folder(m.ID)
			inList[pkg] = listSettingsTarget{m.ID, m.DisplayName(), folder, settingsTwin(m, folder)}
		}
	}
	for _, en := range st.List {
		add(st.Ix.ByID[en.Instance])
	}
	for _, m := range st.Ix.Mods {
		add(m)
	}
	return inList
}

// listSettingsPlanner builds a ListSettingsPlan: a row per Mod, in the order first seen.
type listSettingsPlanner struct {
	plan   *ListSettingsPlan
	inList map[string]listSettingsTarget
	byPkg  map[string]int
	want   map[string]bool // the packages chosen (none: all)
}

// pick reports whether a package's settings are chosen.
func (lp *listSettingsPlanner) pick(pkg string) bool {
	return len(lp.want) == 0 || lp.want[packageBase(strings.ToLower(pkg))]
}

// row is the plan's row for a package, added the first time.
func (lp *listSettingsPlanner) row(pkg, name string) *ListSettingsMod {
	plan := lp.plan
	k := packageBase(strings.ToLower(pkg))
	if i, ok := lp.byPkg[k]; ok {
		return &plan.Mods[i]
	}
	r := ListSettingsMod{Mod: name, PackageID: strings.ToLower(pkg)}
	if h, ok := lp.inList[k]; ok && h.folder != "" {
		r.Mod, r.Instance = h.name, h.id
	} else {
		r.Missing = true
	}
	if r.Mod == "" {
		r.Mod = r.PackageID
	}
	lp.byPkg[k] = len(plan.Mods)
	plan.Mods = append(plan.Mods, r)
	return &plan.Mods[len(plan.Mods)-1]
}

// planFiles plans the Mod settings files in cfg: written when missing, or when replace is
// set and they differ. A file under the Mod's other folder name counts as the Mod's: the game
// reads either, with or without Steam, so it is kept, or replaced, with the other.
func (lp *listSettingsPlanner) planFiles(s *PackSettings, cfg string, replace bool) {
	for _, f := range s.Files {
		if !lp.pick(f.PackageID) {
			continue
		}
		r := lp.row(f.PackageID, f.Name)
		if r.Missing {
			r.Files = append(r.Files, ListSettingsFile{Class: f.Class})
			continue
		}
		target := lp.inList[packageBase(r.PackageID)]
		lf := listSettingsFile(cfg, target.folder, f)
		var twin ListSettingsFile
		if target.twin != "" {
			twin = listSettingsFile(cfg, target.twin, f)
		}
		lf.Write = !lf.Exists && !twin.Exists || replace && !lf.Same
		if lf.Exists || lf.Write {
			r.Files = append(r.Files, lf)
		}
		if twin.Exists {
			twin.Write = replace && !twin.Same
			r.Files = append(r.Files, twin)
		}
	}
}

// planHugsLib plans the HugsLib settings entries against the current file hugs.
func (lp *listSettingsPlanner) planHugsLib(s *PackSettings, hugs []byte, replace bool) {
	for _, h := range s.HugsLib {
		if !lp.pick(h.PackageID) {
			continue
		}
		r := lp.row(h.PackageID, h.Name)
		lf := ListSettingsFile{Class: h.ID, To: filepath.ToSlash(HugsLibSettingsFile), HugsLib: true}
		if !r.Missing {
			lf.Exists, lf.Same = hugsLibHas(hugs, h.ID, h.XML)
			lf.Write = !lf.Exists || replace && !lf.Same
		}
		r.Files = append(r.Files, lf)
	}
}

// listSettingsFile is what the Config folder has for a list's settings file under folder.
func listSettingsFile(cfg, folder string, f PackSettingsFile) ListSettingsFile {
	to := SettingsFile(folder, f.Class)
	lf := ListSettingsFile{Class: f.Class, To: to}
	if b, err := os.ReadFile(filepath.Join(cfg, to)); err == nil {
		lf.Exists, lf.Same = true, string(b) == f.XML
	} else if _, lerr := os.Lstat(filepath.Join(cfg, to)); lerr == nil {
		lf.Exists = true
	}
	return lf
}

// writeListSettings writes the planned settings files (an existing one goes to the recycle
// bin first) and puts the HugsLib entries into a copy of hugs. It returns that copy and the
// HugsLib entries that changed it, for the caller to write.
func (a *App) writeListSettings(plan *ListSettingsPlan, s *PackSettings, cfg string, hugs []byte) ([]byte, []*ListSettingsFile) {
	xmlOf := map[string]PackSettingsFile{}
	for _, f := range s.Files {
		xmlOf[packageBase(strings.ToLower(f.PackageID))+"\x00"+strings.ToLower(f.Class)] = f
	}
	hugsOf := map[string]PackHugsLib{}
	for _, h := range s.HugsLib {
		hugsOf[strings.ToLower(h.ID)] = h
	}
	cur := hugs
	var hugsFiles []*ListSettingsFile
	for i := range plan.Mods {
		r := &plan.Mods[i]
		for j := range r.Files {
			lf := &r.Files[j]
			if !lf.Write || lf.Own {
				continue
			}
			if lf.HugsLib {
				next, changed, err := putHugsLibPack(cur, lf.Class, hugsOf[strings.ToLower(lf.Class)].XML, true)
				if err != nil {
					lf.Err = err.Error()
					continue
				}
				if changed {
					cur = next
					hugsFiles = append(hugsFiles, lf)
				}
				continue
			}
			f := xmlOf[packageBase(r.PackageID)+"\x00"+strings.ToLower(lf.Class)]
			dst := filepath.Join(cfg, lf.To)
			if lf.Exists {
				if err := a.ToTrash(dst); err != nil {
					lf.Err = err.Error()
					continue
				}
			}
			if err := writeNewFile(dst, []byte(f.XML), f.Modified); err != nil {
				lf.Err = err.Error()
			}
		}
	}
	return cur, hugsFiles
}

// packSettingsFrom is a SettingsCarry's From for a file the pack itself carries.
const packSettingsFrom = "the pack's settings"

package app

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// Settings some Mods keep in files of their own (10 §1, 07 §7.3), beside the game's
// Config/Mod_<folder>_<class>.xml. Nothing in the game says which file that is, so only the
// files listed here are ever read or written: each was found in the Mod's decompiled code
// (December 2026). Presets, caches, exports and state do not travel.

// PackOwnFile is a settings file a Mod keeps for itself, or with Entry the Mod's own entry
// of a file several Mods share.
type PackOwnFile struct {
	PackageID string    `json:"package_id"`
	Name      string    `json:"name,omitempty"`
	Path      string    `json:"path"` // below the save data root, with slashes
	Entry     bool      `json:"entry,omitempty"`
	Modified  time.Time `json:"modified,omitzero"`
	Text      string    `json:"text"`
}

// ownRule is one file (or, with * in a name, files) of a package below the save data root.
type ownRule struct{ pkg, path string }

const rimHUDPkg, rimHUDConfig = "jaxe.rimhud", "Config/RimHUD/Config.xml"

// ownCarried travel.
var ownCarried = []ownRule{
	// the per-item limits, edited by hand; its sliders are in the game's file
	{"ogre.ogrestack", "OgreStack/Overrides.xml"},
	// RimHUD writes these together: Config.xml names the preset, or the layout is in the others
	{rimHUDPkg, rimHUDConfig},
	{rimHUDPkg, "Config/RimHUD/Docked.xml"},
	{rimHUDPkg, "Config/RimHUD/Floating.xml"},
	{rimHUDPkg, "Config/RimHUD/Presets/*.xml"},
	// options and the changed items (stack limits too) and genes; the saved pawns beside it stay
	{"void.charactereditor", "CharacterEditor/options.txt"},
	{"kopp.caravanitemselectionenhanced", "Config/Mod_Caravan Item Selection Enhanced_Settings_CaravanUI.xml"},
	{"zal.musicmanager", "Config/SongDatabase.xml"},
}

// ownLeft stay: the player is told when an enabled Mod has them.
var ownLeft = []ownRule{
	{"vr.missilegirl", "MissileGirl/Mod_*.xml"}, // named after the folder, tuned to the computer
	{"andromeda.usefulmarks", "Config/UsefulMarks_Presets.xml"},
	{"zal.statueofanimal", "Config/StatueOfAnimal.xml"},
	{"mlie.amnabisflags", "Config/AmnabisFlags.xml"},
	{"save.storage.bills.policies", "Config/SaveStorageBillsPolicies/*/*.xml"},
	{"gabrieel1482.raidvehicleframework", "Config/VehicleRaidFramework/Presets/*.xml"},
	{"rimiris.rimiris.beta", "RimIrisPresets/*"},
	{"costel.layeredapparel", "LayeredApparel/*.lam"},
	{"gogatio.mechanoidupgrades", "MechanoidUpgradesSets/*.mus"},
	{"aoba.framework", "Config/FFF_PaintPresets/*"},
	{"hlx.ultratechalteredcarbon", "Config/AC_PawnTemplates.xml"},
	{"cj.rimtalk", "Config/RimTalk/Presets/*.json"},
	{"m00nl1ght.geologicallandforms", "Config/CustomLandforms-v*/*"},
}

// frameworkSettings is ModSettingsFramework's one file for every Mod with patches of its
// kind; the library ships inside Vanilla Expanded Framework, ReGrowth 2 and others. It is a
// dictionary by package ID, so each Mod's entry travels alone.
const frameworkSettings = "Config/ModSettingsFrameworkMod_Settings.xml"

// matches: rel is one of the rule's files (the case of names is Windows').
func (r ownRule) matches(rel string) bool {
	ok, _ := path.Match(strings.ToLower(r.path), strings.ToLower(rel))
	return ok
}

// ownPath: rel is on the list of files that travel, whichever Mod's.
func ownPath(rel string) bool {
	if strings.EqualFold(rel, frameworkSettings) {
		return true
	}
	for _, r := range ownCarried {
		if r.matches(rel) {
			return true
		}
	}
	return false
}

// known: this RimArcho knows the file as the package's. A newer one's list may carry others,
// which are left alone.
func (f PackOwnFile) known() bool {
	if f.Entry {
		return f.Path == frameworkSettings
	}
	for _, r := range ownCarried {
		if r.pkg == packageBase(strings.ToLower(f.PackageID)) && r.matches(f.Path) {
			return true
		}
	}
	return false
}

// check refuses a path that leaves the save data root and, of the files known here, text
// that is not what the Mod writes.
func (f PackOwnFile) check() error {
	if !filepath.IsLocal(filepath.FromSlash(f.Path)) || path.Clean(f.Path) != f.Path || strings.ContainsAny(f.Path, `\:`) {
		return fmt.Errorf("settings of %s: invalid path %q", f.PackageID, f.Path)
	}
	if !f.known() {
		return nil
	}
	if b := path.Base(f.Path); sanitizeFilename(b) != b {
		return fmt.Errorf("settings of %s: invalid path %q", f.PackageID, f.Path)
	}
	if len(f.Text) > settingsFileMax || !ownText(f.Path, []byte(f.Text)) {
		return fmt.Errorf("settings of %s (%s): not a settings file", f.PackageID, f.Path)
	}
	if f.Entry && frameworkOwner(f.Text) != packageBase(strings.ToLower(f.PackageID)) {
		return fmt.Errorf("settings of %s (%s): not its entry", f.PackageID, f.Path)
	}
	return nil
}

// ownText: b is UTF-8 text, and one XML element in an .xml.
func ownText(rel string, b []byte) bool {
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return false
	}
	if strings.EqualFold(path.Ext(rel), ".xml") {
		_, err := parseXMLTree(b)
		return err == nil
	}
	return true
}

// ownFiles lists the regular files of a rule below root, as paths with slashes; a link on
// the way is not followed.
func ownFiles(root, rule string) []string {
	return findOwnFiles(root, rule, nil)
}

func findOwnFiles(root, rule string, failed func(string, error)) []string {
	found := []string{""}
	parts := strings.Split(rule, "/")
	for i, p := range parts {
		var next []string
		for _, dir := range found {
			names := []string{p}
			if strings.Contains(p, "*") {
				names = nil
				ents, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
				if err != nil && !os.IsNotExist(err) && failed != nil {
					failed(dir, err)
				}
				for _, e := range ents {
					if ok, _ := path.Match(strings.ToLower(p), strings.ToLower(e.Name())); ok {
						names = append(names, e.Name())
					}
				}
			}
			for _, n := range names {
				rel := path.Join(dir, n)
				fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
				switch {
				case err != nil:
					if !os.IsNotExist(err) && failed != nil {
						failed(rel, err)
					}
				case i == len(parts)-1 && fi.Mode().IsRegular(), i < len(parts)-1 && (fi.IsDir() || rel == "Config"):
					next = append(next, rel)
				}
			}
		}
		found = next
	}
	return found
}

// ownDst is the file rel names below root. A folder of the Mod's that is a link is refused;
// Config itself may be one, as for the other settings files.
func ownDst(root, rel string) (string, error) {
	parts := strings.Split(rel, "/")
	for i := 1; i < len(parts); i++ {
		dir := path.Join(parts[:i]...)
		fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(dir)))
		if err == nil && !fi.IsDir() && dir != "Config" {
			return "", fmt.Errorf("%s is not a plain folder", dir)
		}
	}
	return filepath.Join(root, filepath.FromSlash(rel)), nil
}

// readOwn reads a file of the list below root: regular, within the size limit and valid.
func readOwn(root, rel string) ([]byte, time.Time, error) {
	p, err := ownDst(root, rel)
	if err != nil {
		return nil, time.Time{}, err
	}
	fi, err := os.Lstat(p)
	if err != nil {
		return nil, time.Time{}, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > settingsFileMax {
		return nil, time.Time{}, fmt.Errorf("%s is not a settings file", rel)
	}
	b, err := os.ReadFile(p)
	if err == nil && !ownText(rel, b) {
		err = fmt.Errorf("%s is not a settings file", rel)
	}
	return b, fi.ModTime(), err
}

// ownReader reads the own files of one save data root; the shared file is read once.
type ownReader struct {
	root   string
	shared map[string]string // package → its entry
	read   bool
	failed func(string, error) // Copy settings reports unreadable files alongside the others
}

// of is the own files of a package; bad: one is there that cannot travel.
func (r *ownReader) of(pkg, name string) (files []PackOwnFile, bad bool) {
	pkg = packageBase(strings.ToLower(pkg))
	for _, rule := range ownCarried {
		if rule.pkg != pkg {
			continue
		}
		for _, rel := range findOwnFiles(r.root, rule.path, r.failed) {
			b, mod, err := readOwn(r.root, rel)
			f := PackOwnFile{PackageID: pkg, Name: name, Path: rel, Modified: mod.UTC(), Text: string(b)}
			if err == nil {
				err = f.check()
			}
			if err != nil {
				if r.failed != nil {
					r.failed(rel, err)
				}
				bad = true
				continue
			}
			files = append(files, f)
		}
	}
	if !r.read {
		r.read = true
		b, _, err := readOwn(r.root, frameworkSettings)
		if err == nil {
			r.shared, err = frameworkEntries(b)
		}
		if err != nil && !os.IsNotExist(err) && r.failed != nil {
			r.failed(frameworkSettings, err)
		}
	}
	if e := r.shared[pkg]; e != "" {
		files = append(files, PackOwnFile{PackageID: pkg, Name: name, Path: frameworkSettings, Entry: true, Text: e})
	}
	return files, bad
}

// left: the package has files that never travel.
func (r *ownReader) left(pkg string) bool {
	for _, rule := range ownLeft {
		if rule.pkg == packageBase(strings.ToLower(pkg)) && len(ownFiles(r.root, rule.path)) > 0 {
			return true
		}
	}
	return false
}

// secret: the text holds something that looks like a key, a token or a password.
func (f PackOwnFile) secret() bool {
	if strings.EqualFold(path.Ext(f.Path), ".xml") {
		return len(secretSpans([]byte(f.Text))) > 0
	}
	for _, v := range strings.FieldsFunc(f.Text, func(c rune) bool { return strings.ContainsRune("|,;\r\n", c) }) {
		if SecretSetting(v) {
			return true
		}
	}
	return false
}

// withoutSecrets empties the values of an XML text that look like keys, tokens or passwords:
// a list or pack is shared, and Mods such as RimTalk keep the player's API key in their
// settings. Text that is no XML comes back as it is, with ok false when it may hold one.
func withoutSecrets(text string) (out string, ok bool) {
	b := []byte(text)
	if _, err := parseXMLTree(b); err != nil {
		return text, !SecretSetting(text)
	}
	spans := secretSpans(b)
	for i := len(spans) - 1; i >= 0; i-- {
		b = splice(b, spans[i][0], spans[i][1], "")
	}
	return string(b), true
}

// secretSpans are the byte ranges of raw's secret values, in order: text and attributes.
func secretSpans(raw []byte) (out [][2]int) {
	root, err := parseXMLTree(raw)
	if err != nil {
		return nil
	}
	var walk func(n *xmlNode, parent string)
	walk = func(n *xmlNode, parent string) {
		for _, at := range n.attrs {
			if !SecretSetting(at.Value, at.Name.Local) {
				continue
			}
			// the value as written in the start tag; one with escapes is not found and takes
			// the whole tag's attributes with it
			tag := raw[n.span.start:n.span.openEnd]
			if i := bytes.Index(tag, []byte(at.Value)); i >= 0 {
				out = append(out, [2]int{n.span.start + i, n.span.start + i + len(at.Value)})
			} else if i := bytes.IndexAny(tag, " \t\r\n"); i >= 0 {
				end := len(tag) - 1
				if n.span.selfClosing() {
					end--
				}
				out = append(out, [2]int{n.span.start + i, n.span.start + end})
				break
			}
		}
		if len(n.kids) == 0 && SecretSetting(strings.TrimSpace(n.text), n.name, parent) {
			out = append(out, [2]int{n.span.openEnd, n.span.closeStart})
		}
		for _, k := range n.kids {
			walk(k, n.name)
		}
	}
	walk(root, "")
	return out
}

// xmlNode is an element with its bytes' offsets, at any depth.
type xmlNode struct {
	name  string
	text  string
	attrs []xml.Attr
	span  xmlSpan
	kids  []*xmlNode
}

func (n *xmlNode) child(name string) *xmlNode {
	if n != nil {
		for _, k := range n.kids {
			if k.name == name {
				return k
			}
		}
	}
	return nil
}

// parseXMLTree reads a document of exactly one root element.
func parseXMLTree(raw []byte) (*xmlNode, error) {
	d := xml.NewDecoder(bytes.NewReader(raw))
	var root *xmlNode
	var open []*xmlNode
	for {
		before := int(d.InputOffset())
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		after := int(d.InputOffset())
		switch t := tok.(type) {
		case xml.StartElement:
			n := &xmlNode{name: t.Name.Local, attrs: t.Attr, span: xmlSpan{start: before, openEnd: after}}
			switch {
			case len(open) > 0:
				p := open[len(open)-1]
				p.kids = append(p.kids, n)
			case root != nil:
				return nil, errors.New("more than one root element")
			default:
				root = n
			}
			open = append(open, n)
		case xml.EndElement:
			n := open[len(open)-1]
			open = open[:len(open)-1]
			n.span.closeStart, n.span.end = before, after
		case xml.CharData:
			if len(open) > 0 {
				open[len(open)-1].text += string(t)
			} else if strings.Trim(string(t), "\ufeff \t\r\n") != "" {
				return nil, errors.New("text outside the root element")
			}
		}
	}
	if root == nil {
		return nil, errors.New("no element")
	}
	return root, nil
}

// frameworkOwner is the package a ModSettingsFramework entry says it is of ("" for none).
func frameworkOwner(elem string) string {
	n, err := parseXMLTree([]byte(elem))
	if err != nil || n.name != "li" {
		return ""
	}
	if id := n.child("packageID"); id != nil {
		return strings.ToLower(strings.TrimSpace(id.text))
	}
	return ""
}

// frameworkDict is the dictionary of ModSettingsFramework's file: <keys> with the package
// IDs and <values> with their entries, in the same order. nil: the file has none yet.
func frameworkDict(raw []byte) (keys, values *xmlNode, err error) {
	root, err := parseXMLTree(raw)
	if err != nil {
		return nil, nil, err
	}
	if root.name != "SettingsBlock" {
		return nil, nil, errors.New("not ModSettingsFramework's settings file: root is <" + root.name + ">")
	}
	dict := root.child("ModSettings").child("modSettingsPerModId")
	if dict == nil || len(dict.kids) == 0 {
		return nil, nil, nil
	}
	keys, values = dict.child("keys"), dict.child("values")
	if keys == nil || values == nil || len(keys.kids) != len(values.kids) {
		return nil, nil, errors.New("ModSettingsFramework's settings file has an unknown form")
	}
	return keys, values, nil
}

// frameworkEntries is each package's entry, as the file has it.
func frameworkEntries(raw []byte) (map[string]string, error) {
	keys, values, err := frameworkDict(raw)
	if err != nil || keys == nil {
		return nil, err
	}
	out := map[string]string{}
	for i, k := range keys.kids {
		pkg := strings.ToLower(strings.TrimSpace(k.text))
		if v := string(raw[values.kids[i].span.start:values.kids[i].span.end]); frameworkOwner(v) == pkg {
			out[pkg] = v
		}
	}
	return out, nil
}

// putFrameworkEntry puts a package's entry into the file raw (nil: none yet); every other
// Mod's bytes stay. An entry that is there is replaced only with replace.
func putFrameworkEntry(raw []byte, pkg, elem string, replace bool) (out []byte, changed bool, err error) {
	var keys, values *xmlNode
	if raw != nil {
		if keys, values, err = frameworkDict(raw); err != nil {
			return nil, false, err
		}
	}
	var key bytes.Buffer
	if err := xml.EscapeText(&key, []byte(pkg)); err != nil {
		return nil, false, err
	}
	keyElem := "<li>" + key.String() + "</li>"
	if keys == nil {
		return []byte("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<SettingsBlock>\n\t<ModSettings>\n\t\t<modSettingsPerModId>\n\t\t\t<keys>\n\t\t\t\t" + keyElem +
			"\n\t\t\t</keys>\n\t\t\t<values>\n\t\t\t\t" + elem + "\n\t\t\t</values>\n\t\t</modSettingsPerModId>\n\t</ModSettings>\n</SettingsBlock>\n"), true, nil
	}
	for i, k := range keys.kids {
		if strings.EqualFold(strings.TrimSpace(k.text), pkg) {
			sp := values.kids[i].span
			if !replace || string(raw[sp.start:sp.end]) == elem {
				return raw, false, nil
			}
			return splice(raw, sp.start, sp.end, elem), true, nil
		}
	}
	add := func(raw []byte, n *xmlNode, elem string) []byte {
		nl := "\n"
		if bytes.Contains(raw, []byte("\r\n")) {
			nl = "\r\n"
		}
		if len(n.kids) > 0 {
			last := n.kids[len(n.kids)-1].span
			return splice(raw, last.end, last.end, nl+indentOf(raw, last.start)+elem)
		}
		return splice(raw, n.span.start, n.span.end, "<"+n.name+">"+elem+"</"+n.name+">")
	}
	// the later one first: the other's offsets stay true
	if keys.span.start > values.span.start {
		return add(add(raw, keys, keyElem), values, elem), true, nil
	}
	return add(add(raw, values, elem), keys, keyElem), true, nil
}

// rimHUDVersion is the version RimHUD stamped its Config.xml with ("" for none).
func rimHUDVersion(raw []byte) string {
	if n, err := parseXMLTree(raw); err == nil {
		for _, at := range n.attrs {
			if at.Name.Local == "Version" {
				return at.Value
			}
		}
	}
	return ""
}

// rimHUDResets: the RimHUD that wrote here would throw away a config stamped carried and
// start with its defaults. Before 1.17.3 it does for any other version; since then only
// for one from before 1.17.0 (07 §5.2).
func rimHUDResets(carried, here string) bool {
	if here == "" || carried == here {
		return false
	}
	return compareRimHUD(here, 1, 17, 3) < 0 || compareRimHUD(carried, 1, 17, 0) < 0
}

// compareRimHUD compares a version stamp with want; a part missing or not a number is 0.
func compareRimHUD(v string, want ...int) int {
	parts := strings.Split(v, ".")
	for i, w := range want {
		n := 0
		if i < len(parts) {
			n, _ = strconv.Atoi(parts[i])
		}
		if n != w {
			return n - w
		}
	}
	return 0
}

// ownRefused says why files of the RimHUD config carried would be reset by the one whose
// config is in root ("" when they would not).
func ownRefused(files []PackOwnFile, root string) string {
	for _, f := range files {
		if f.Path != rimHUDConfig || !f.known() {
			continue
		}
		b, _, err := readOwn(root, rimHUDConfig)
		if err != nil {
			return ""
		}
		if carried, here := rimHUDVersion([]byte(f.Text)), rimHUDVersion(b); rimHUDResets(carried, here) {
			return fmt.Sprintf("written by RimHUD %s; RimHUD %s here would reset it", carried, here)
		}
	}
	return ""
}

// collectOwn adds the own files of a listed Mod to a list's or pack's settings; what cannot
// or must not travel names the Mod in Left.
func (s *PackSettings) collectOwn(r *ownReader, pkg, name string, total *int) {
	files, left := r.of(pkg, name)
	for _, f := range files {
		if f.secret() || *total+len(f.Text) > settingsTotalMax {
			left = true
			continue
		}
		*total += len(f.Text)
		s.Own = append(s.Own, f)
	}
	if left || r.left(pkg) {
		s.Left = append(s.Left, name)
	}
}

// planOwn plans the own files against root: a file here is kept unless replace.
func (lp *listSettingsPlanner) planOwn(s *PackSettings, root string, replace bool) {
	refused := ownRefused(s.Own, root)
	shared, _, serr := readOwn(root, frameworkSettings)
	var entries map[string]string
	if serr == nil {
		entries, serr = frameworkEntries(shared)
	}
	for _, f := range s.Own {
		if !f.known() || !lp.pick(f.PackageID) {
			continue
		}
		r := lp.row(f.PackageID, f.Name)
		lf := ListSettingsFile{To: f.Path, Own: true, Entry: f.Entry}
		if r.Missing {
			r.Files = append(r.Files, lf)
			continue
		}
		var err error
		if f.Entry {
			if serr != nil && !errors.Is(serr, os.ErrNotExist) {
				err = serr
			}
			e := entries[packageBase(strings.ToLower(f.PackageID))]
			lf.Exists, lf.Same = e != "", e == f.Text
		} else {
			var dst string
			if dst, err = ownDst(root, f.Path); err == nil {
				if _, lerr := os.Lstat(dst); lerr == nil {
					b, _, _ := readOwn(root, f.Path)
					lf.Exists, lf.Same = true, string(b) == f.Text
				}
			}
		}
		if err != nil {
			lf.Err = err.Error()
		} else if refused != "" && packageBase(r.PackageID) == rimHUDPkg && !lf.Same {
			lf.Why = refused
		} else {
			lf.Write = !lf.Exists || replace && !lf.Same
		}
		r.Files = append(r.Files, lf)
	}
}

// writeOwn writes the planned own files; one that is here goes to the recycle bin first, the
// shared file too.
func (a *App) writeOwn(plan *ListSettingsPlan, s *PackSettings, root string) {
	of := map[string]PackOwnFile{}
	key := func(pkg, rel string) string { return packageBase(strings.ToLower(pkg)) + "\x00" + rel }
	for _, f := range s.Own {
		of[key(f.PackageID, f.Path)] = f
	}
	var shared []*ListSettingsFile
	var entries []PackOwnFile
	for i := range plan.Mods {
		r := &plan.Mods[i]
		for j := range r.Files {
			lf := &r.Files[j]
			if !lf.Own || !lf.Write {
				continue
			}
			f := of[key(r.PackageID, lf.To)]
			if lf.Entry {
				shared, entries = append(shared, lf), append(entries, f)
			} else if err := a.putOwn(root, f, lf.Exists); err != nil {
				lf.Err = err.Error()
			}
		}
	}
	if len(entries) == 0 {
		return
	}
	if err := a.putEntries(root, entries); err != nil {
		for _, lf := range shared {
			lf.Err = err.Error()
		}
	}
}

// putOwn writes one own file below root, the one there to the recycle bin first.
func (a *App) putOwn(root string, f PackOwnFile, exists bool) error {
	dst, err := ownDst(root, f.Path)
	if err != nil {
		return err
	}
	if exists {
		if err := a.ToTrash(dst); err != nil {
			return err
		}
	}
	return writeNewFile(dst, []byte(f.Text), f.Modified)
}

// putEntries replaces or adds Mods' entries in the shared file below root, which goes to the
// recycle bin first; the other Mods' entries stay.
func (a *App) putEntries(root string, entries []PackOwnFile) error {
	raw, _, err := readOwn(root, frameworkSettings)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	cur, any := raw, false
	for _, f := range entries {
		next, changed, err := putFrameworkEntry(cur, packageBase(strings.ToLower(f.PackageID)), f.Text, true)
		if err != nil {
			return err
		}
		cur, any = next, any || changed
	}
	if !any {
		return nil
	}
	dst, err := ownDst(root, frameworkSettings)
	if err != nil {
		return err
	}
	if raw != nil {
		if err := a.ToTrash(dst); err != nil {
			return err
		}
	}
	return writeReplace(dst, cur)
}

// seedOwn writes a pack's own files into its user data, missing ones only.
func seedOwn(s *PackSettings, folderOf map[string]string, root string, dryRun bool) (out []SettingsCarry) {
	for _, f := range s.Own {
		if !f.known() || folderOf[packageBase(strings.ToLower(f.PackageID))] == "" {
			continue
		}
		c := SettingsCarry{Mod: f.Name, From: packSettingsFrom, To: f.Path}
		dst, err := ownDst(root, f.Path)
		if err == nil && f.Entry {
			raw, _, rerr := readOwn(root, f.Path)
			if rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				err = rerr
			} else {
				next, changed, perr := putFrameworkEntry(raw, packageBase(strings.ToLower(f.PackageID)), f.Text, false)
				if err = perr; err == nil {
					if !changed {
						continue
					}
					if !dryRun {
						err = writeReplace(dst, next)
					}
				}
			}
		} else if err == nil {
			if _, lerr := os.Lstat(dst); lerr == nil {
				continue
			}
			if !dryRun {
				err = writeNewFile(dst, []byte(f.Text), f.Modified)
			}
		}
		if err != nil {
			c.Err = err.Error()
		}
		out = append(out, c)
	}
	return out
}

// ownCopies is "copy settings from…" for a Mod's own files: from another root to this one.
func ownCopies(r *ownReader, root, pkg string, row SettingsCopy) (out []SettingsCopy) {
	r.failed = func(rel string, err error) {
		cp := row
		cp.From, cp.To, cp.Err = rel, rel, err.Error()
		out = append(out, cp)
	}
	files, _ := r.of(pkg, row.Mod)
	r.failed = nil
	refused := ownRefused(files, root)
	here := &ownReader{root: root}
	have := map[string]string{}
	cur, _ := here.of(pkg, row.Mod)
	for _, f := range cur {
		have[strings.ToLower(f.Path)] = f.Text
	}
	for _, f := range files {
		cp := row
		cp.From, cp.To, cp.own = f.Path, f.Path, &f
		text, ok := have[strings.ToLower(f.Path)]
		cp.Same = ok && text == f.Text
		cp.Replace = ok && !cp.Same
		dst, err := ownDst(root, f.Path)
		if err == nil && !ok && !f.Entry {
			_, lerr := os.Lstat(dst)
			cp.Replace = lerr == nil // here, but not a readable settings file
		}
		if err == nil && f.Entry {
			if raw, _, rerr := readOwn(root, f.Path); rerr == nil {
				_, err = frameworkEntries(raw)
			} else if !errors.Is(rerr, os.ErrNotExist) {
				err = rerr
			}
		}
		if err == nil && refused != "" && !cp.Same {
			err = errors.New(refused)
		}
		if err != nil {
			cp.Err = err.Error()
		}
		out = append(out, cp)
	}
	return out
}

// copyOwn writes the planned copies of own files.
func (a *App) copyOwn(copies []SettingsCopy, root string) {
	var shared []*SettingsCopy
	var entries []PackOwnFile
	for i := range copies {
		cp := &copies[i]
		if cp.own == nil || cp.Same || cp.Err != "" {
			continue
		}
		if cp.own.Entry {
			shared, entries = append(shared, cp), append(entries, *cp.own)
		} else if err := a.putOwn(root, *cp.own, cp.Replace); err != nil {
			cp.Err = err.Error()
		}
	}
	if len(entries) == 0 {
		return
	}
	if err := a.putEntries(root, entries); err != nil {
		for _, cp := range shared {
			cp.Err = err.Error()
		}
	}
}

// copyOwnFiles copies every listed file from one save data root to another where it is
// missing: a new Game Config's or pack's first settings.
func copyOwnFiles(from, to string) (copied []string, err error) {
	rules := append([]ownRule{{"", frameworkSettings}}, ownCarried...)
	for _, r := range rules {
		for _, rel := range ownFiles(from, r.path) {
			dst, err := ownDst(to, rel)
			if err != nil {
				continue // a link there: the player's
			}
			if _, err := os.Lstat(dst); err == nil {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return copied, err
			}
			if err := writeCopy(filepath.Join(from, filepath.FromSlash(rel)), dst); err != nil {
				return copied, err
			}
			copied = append(copied, rel)
		}
	}
	return copied, nil
}

// ownTrashable: p is a regular file of the list below a Game Config's save data root (02 §3).
func ownTrashable(p, root string) bool {
	dir, rel := filepath.Dir(p), filepath.Base(p)
	for range 4 { // the longest path listed has four parts
		if ownPath(rel) && samePath(dir, root) {
			dst, err := ownDst(root, rel)
			if err != nil {
				return false
			}
			fi, err := os.Lstat(dst)
			return err == nil && fi.Mode().IsRegular()
		}
		dir, rel = filepath.Dir(dir), filepath.Base(dir)+"/"+rel
	}
	return false
}

// ownConfigFile finds the installed Mod whose own settings a file of the Config folder is.
func ownConfigFile(st *LoadoutState, name string) (instance, mod string, listed, ok bool) {
	for _, r := range ownCarried {
		if !r.matches("Config/" + name) {
			continue
		}
		for _, en := range st.List {
			if m := st.Ix.ByID[en.Instance]; m != nil && packageBase(strings.ToLower(m.PackageID)) == r.pkg {
				return m.ID, m.DisplayName(), true, true
			}
		}
		for _, m := range st.Ix.Mods {
			if m.Kind != source.Official && packageBase(strings.ToLower(m.PackageID)) == r.pkg {
				return m.ID, m.DisplayName(), false, true
			}
		}
	}
	return "", "", false, false
}

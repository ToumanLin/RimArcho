package app

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/order"
	"github.com/ToumanLin/RimArcho/internal/savefile"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Loadout exchange (13 §4.2): a text list of packageIds, a ModsConfig.xml, or the mod list
// stored in a save file's <meta>.

// Export formats.
const (
	FormatText       = "text"
	FormatModsConfig = "modsconfig"
	FormatSave       = "save"
	// FormatArcho is a RimArcho list (07 §7.3): a pack.json without files, so each mod
	// carries its lineage, workshop ID and content hash and an import sees which match.
	FormatArcho = "archo"
)

// ExportLoadout renders the workspace in a format.
func (a *App) ExportLoadout(format string) ([]byte, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	return a.exportList(st, format, false)
}

// ExportLoadoutWith is ExportLoadout; with settings a RimArcho list carries the list's Mod
// settings (07 §7.3).
func (a *App) ExportLoadoutWith(format string, settings bool) ([]byte, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	return a.exportList(st, format, settings)
}

// ExportPlan renders a plan (current or not) in a format, as this game reads it.
func (a *App) ExportPlan(planID int64, format string) ([]byte, error) {
	return a.ExportPlanWith(planID, format, false)
}

// ExportPlanWith is ExportPlan; with settings a RimArcho list carries the Mod settings of
// the plan's Mods as this Game Config has them (07 §7.3).
func (a *App) ExportPlanWith(planID int64, format string, settings bool) ([]byte, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	p, err := a.Store.PlanByID(planID)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("no plan %d", planID)
	}
	ps, err := a.PlanState(st, p)
	if err != nil {
		return nil, err
	}
	return a.exportList(ps, format, settings)
}

// ErrSettingsFormat: only a RimArcho list carries Mod settings.
var ErrSettingsFormat = errors.New("only a RimArcho list (--format archo) carries Mod options")

func (a *App) exportList(st *LoadoutState, format string, settings bool) ([]byte, error) {
	if settings && format != FormatArcho {
		return nil, ErrSettingsFormat
	}
	tokens := st.Reg.Tokens(st.List, func(id string) string {
		if m := st.Ix.ByID[id]; m != nil {
			return m.PackageID
		}
		return ""
	})
	names, ws := map[string]string{}, map[string]string{}
	for i, t := range tokens {
		if i < len(st.List) {
			if m := st.Ix.ByID[st.List[i].Instance]; m != nil {
				names[t] = m.DisplayName()
				if w := m.WorkshopID(); w != "" {
					ws[t] = w
				}
			}
		}
	}
	game := st.Ix.Env.GameVersion
	if game == "" && st.File != nil {
		game = st.File.Version
	}
	switch format {
	case FormatArcho:
		p := &Pack{Format: PackFormat, Name: st.Plan.Name, Created: a.Now().UTC(), Game: game, Env: st.Ix.Env.Name, Light: true,
			Versions: a.PlanAllowedVersions(st, st.Plan)}
		for _, e := range st.List {
			if m := st.Ix.ByID[e.Instance]; m != nil {
				p.Entries = append(p.Entries, packEntryOf(m))
			} else {
				p.Entries = append(p.Entries, PackEntry{PackageID: strings.TrimSuffix(e.Missing, "_steam"), Name: e.Name, WorkshopID: e.WorkshopID, Lineage: e.Lineage})
			}
		}
		p.Groups = st.sharedGroups()
		if settings {
			if p.Settings = a.collectSettings(st); p.Settings.Empty() && !p.Settings.hasReport() {
				p.Settings = nil
			}
		}
		p.Format = listFormat(p)
		b, _ := json.MarshalIndent(p, "", "  ")
		return append(b, '\n'), nil
	case FormatRML:
		return RML(game, tokens, ws, names), nil
	case FormatRimCrow:
		// The share code's list name is the plan's (07 §7.4).
		code, err := ShareCode(st.Plan.Name, game, tokens, ws, names)
		return []byte(code + "\n"), err
	case FormatRimCrowXML:
		return RimCrowXML(tokens, ws, names), nil
	case FormatWorkshop:
		return a.workshopLinks(st), nil
	case FormatRimStack:
		return RimStackList(st.Plan.Name, tokens), nil
	case FormatRimStackText:
		return RimStackText(game, tokens, ws, names), nil
	case FormatRimSort:
		format = FormatModsConfig
	}
	switch format {
	case "", FormatText:
		var b strings.Builder
		fmt.Fprintf(&b, "# RimArcho loadout, env:%s, %d mods, %s\n", st.Ix.Env.Name, len(tokens), a.Now().In(a.Loc).Format("2006-01-02 15:04"))
		fmt.Fprintf(&b, "# one packageId per line in load order; text after # is ignored (archo loadout import <file>)\n")
		for i, t := range tokens {
			name := ""
			if i < len(st.List) {
				if m := st.Ix.ByID[st.List[i].Instance]; m != nil {
					name = m.DisplayName()
				} else {
					name = "missing"
				}
			}
			fmt.Fprintf(&b, "%s  # %s\n", t, name)
		}
		return []byte(b.String()), nil
	case FormatModsConfig:
		version := st.Ix.Env.GameVersion
		if version == "" && st.File != nil {
			version = st.File.Version
		}
		var known []string
		for _, m := range st.Ix.Mods {
			if m.Kind == source.Official && m.PackageID != "ludeon.rimworld" && m.Status == identity.Live {
				known = append(known, m.PackageID)
			}
		}
		return loadout.Render(nil, version, tokens, known)
	}
	return nil, fmt.Errorf("unknown format %q (archo, text, modsconfig, rimsort, rml, rimcrow, rimcrow-xml, rimstack, rimstack-text, workshop)", format)
}

// workshopLinks writes the list as Workshop links in load order, then names what is not in
// the Workshop (official content, local mods, missing entries) in a comment (07 §7.3).
func (a *App) workshopLinks(st *LoadoutState) []byte {
	var links, other []string
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		switch {
		case m == nil:
			other = append(other, strings.TrimSuffix(e.Missing, "_steam")+" (not installed)")
		case m.WorkshopID() != "":
			name := strings.NewReplacer("[", "(", "]", ")").Replace(m.DisplayName())
			links = append(links, fmt.Sprintf("- [%s](https://steamcommunity.com/sharedfiles/filedetails/?id=%s)", name, m.WorkshopID()))
		default:
			other = append(other, m.DisplayName())
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s: %d mods, %d in the Workshop (%s)\n", st.Plan.Name, len(st.List), len(links), a.Now().In(a.Loc).Format("2006-01-02"))
	for _, l := range links {
		b.WriteString(l + "\n")
	}
	if len(other) > 0 {
		fmt.Fprintf(&b, "\n# not in the Workshop: %s\n", strings.Join(other, ", "))
	}
	return []byte(b.String())
}

// ImportedList is a mod list read from a file.
type ImportedList struct {
	Format string
	Tokens []string
	Names  map[string]string // packageId → name, when the file has them (saves)
	Game   string            // game version the file names
	Title  string            // the list's own name (share codes)
	// Workshop maps packageIds to workshop IDs when the list has them; WorkshopOnly are
	// entries known only by workshop ID (resolved against installed mods on import).
	Lineages     map[string]string // packageId → source lineage (RimArcho lists)
	Workshop     map[string]string
	WorkshopOnly []string
	// Unresolved are WorkshopOnly IDs no installed mod has (import notes them, 07 §7).
	Unresolved []string
	// Hashes maps packageIds to content hashes (RimArcho lists): an import uses the copy
	// with that content when there is one, and the preview tells the others apart.
	Hashes map[string]string
	// Versions are the game versions a RimArcho list was meant for (07 §1.6).
	Versions []string
	// Groups: the groups a RimArcho list carries (07 §7.3).
	Groups loadout.Groups
	// Settings: the Mod settings a RimArcho list carries (07 §7.3); applied only when the
	// player asks (ApplyListSettings).
	Settings *PackSettings
}

// Hash is the content hash a RimArcho list gives pkg ("" for none).
func (l *ImportedList) Hash(pkg string) string { return l.Hashes[strings.ToLower(pkg)] }

// ReadLoadoutFile reads a list file in any supported format (07 §7), or a RimCrow share
// code given instead of a path.
func ReadLoadoutFile(path string) (*ImportedList, error) {
	if _, err := os.Stat(path); err != nil && shareCodeRe.MatchString(strings.TrimSpace(path)) {
		return parseShareCode(path)
	}
	if !strings.EqualFold(filepath.Ext(path), ".rws") {
		if fi, err := os.Stat(path); err == nil && fi.Size() < 16<<20 {
			b, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			if !bytes.Contains(b[:min(len(b), 4096)], []byte("<savegame")) && savefile.Detect(b[:min(len(b), 4096)]) == savefile.Plain {
				return ParseList(b)
			}
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	br := bufio.NewReader(f)
	sr, err := savefile.NewReader(br) // a save a Mod compressed (12 §1.3)
	if err != nil {
		return nil, err
	}
	defer sr.Close()
	head, _ := br.Peek(4096)
	switch {
	case sr.Compression != savefile.Plain || strings.EqualFold(filepath.Ext(path), ".rws") || bytes.Contains(head, []byte("<savegame")):
		return readSaveMeta(sr)
	case bytes.Contains(head, []byte("<ModsConfigData")):
		mc, err := loadout.ReadModsConfig(path)
		if err != nil {
			return nil, err
		}
		return &ImportedList{Format: FormatModsConfig, Tokens: mc.Active, Game: mc.Version}, nil
	}
	l := &ImportedList{Format: FormatText}
	sc := bufio.NewScanner(br)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		if fs := strings.Fields(line); len(fs) > 0 {
			l.Tokens = append(l.Tokens, strings.ToLower(fs[0]))
		}
	}
	return l, sc.Err()
}

// readSaveMeta reads a save's <meta> (savefile.ReadMeta) as an imported list: game
// version, packageIds in load order, and their names for "Not installed" entries.
func readSaveMeta(r io.Reader) (*ImportedList, error) {
	h, err := savefile.ReadMeta(r)
	if err != nil {
		return nil, err
	}
	l := &ImportedList{Format: FormatSave, Names: map[string]string{}, Game: h.GameVersion, Tokens: h.ModIDs}
	for i, id := range h.ModIDs {
		if i < len(h.ModNames) {
			l.Names[id] = h.ModNames[i]
		}
	}
	return l, nil
}

// ImportLoadout replaces the workspace with a file's list (one undoable step; nothing is
// written to ModsConfig.xml until save).
func (a *App) ImportLoadout(path string) (*EditResult, *ImportedList, error) {
	il, err := ReadLoadoutFile(path)
	if err != nil {
		return nil, nil, err
	}
	if len(il.Tokens) == 0 && len(il.WorkshopOnly) == 0 {
		return nil, il, fmt.Errorf("%s: no mods in the file", path)
	}
	label := filepath.Base(path)
	if il.Format == "rimcrow-share" {
		label = "share code"
	}
	r, err := a.importList(il, label)
	return r, il, err
}

// importList replaces the workspace with a list; workshop-only entries become the
// installed mod with that workshop ID, or are noted in il.Unresolved.
func (a *App) importList(il *ImportedList, label string) (*EditResult, error) {
	return a.ApplyImport(il, label, false)
}

// ApplyImport puts an imported list into the workspace as one undoable step (nothing is
// written to ModsConfig.xml until save): it replaces the list, or with merge keeps the
// list and adds the imported list's installed mods it lacks (MergedEntries).
func (a *App) ApplyImport(il *ImportedList, label string, merge bool) (*EditResult, error) {
	op := "import " + label
	if merge {
		op = "add from " + label
	}
	r, err := a.edit(op, func(st *LoadoutState, l loadout.List) (loadout.List, []string, error) {
		if merge {
			out := MergedEntries(st, il)
			st.mergeGroups(l, out, il.Groups)
			return out, nil, nil
		}
		list, unresolved := ImportedEntries(st, il)
		il.Unresolved = unresolved
		st.importGroups(list, il)
		return list, nil, nil
	})
	if err != nil || merge {
		return r, err
	}
	// A list chosen over both settles the reset question (07 §4.3).
	if _, err := a.keepList(r.State.Plan.ID, r.State.Ix.Env.UserDataRoot); err != nil {
		return nil, err
	}
	return r, nil
}

// ImportedEntries is the list an import would make, without changing anything: the
// tokens resolved against the installed mods (entries that match nothing are kept, as in
// ModsConfig.xml), then the workshop-only entries by their installed mod. Unresolved are
// the workshop IDs no installed mod has.
func ImportedEntries(st *LoadoutState, il *ImportedList) (list loadout.List, unresolved []string) {
	tokens := append([]string(nil), il.Tokens...)
	if len(il.WorkshopOnly) > 0 {
		byWS := map[string]string{}
		for _, m := range st.Ix.Mods {
			if m.Status == identity.Live && m.WorkshopID() != "" {
				if _, ok := byWS[m.WorkshopID()]; !ok || st.Reg.Loadable(m.ID) {
					byWS[m.WorkshopID()] = m.PackageID
				}
			}
		}
		for _, ws := range il.WorkshopOnly {
			if p := byWS[ws]; p != "" {
				tokens = append(tokens, p)
			} else {
				unresolved = append(unresolved, ws)
			}
		}
	}
	list, _ = st.Reg.FromTokens(tokens)
	for i, e := range list {
		if e.Missing != "" {
			if id := importCopy(st, e.Missing, il.Lineages[e.Missing], il.Hash(e.Missing)); id != "" && list.Index(id) < 0 {
				list[i] = loadout.Entry{Instance: id}
			}
		}
	}
	list = append(keptOfficial(st, il), list...)
	for i, e := range list {
		if e.Missing != "" {
			list[i].Name = il.Names[e.Missing]
			list[i].WorkshopID = il.Workshop[e.Missing]
			list[i].Lineage = il.Lineages[e.Missing]
		}
		if m := st.Ix.ByID[e.Instance]; m != nil && il.Hash(m.PackageID) != "" && !SameContent(m, il.Hash(m.PackageID)) {
			if c := sameContentCopy(st, m.PackageID, il.Hash(m.PackageID)); c != "" && list.Index(c) < 0 {
				list[i].Instance = c
			}
		}
	}
	return list, unresolved
}

// importCopy is the copy an import links for a packageId the game sees no copy of (07 §7.1
// "Copies the game does not see"): a live deployable copy (another game's Mods/, SteamCMD,
// an extra folder, the lock library; 09 §3) that lists the game's version, else the only
// such copy, whatever it lists (the version finding then flags it). Among several, the one
// with the list's content, then its lineage. "" when there is none, or several and none
// lists the version.
func importCopy(st *LoadoutState, token, lineage, hash string) string {
	base := packageBase(strings.ToLower(token))
	mm := st.GameMM()
	var all, listing []*store.Mod
	for _, m := range st.Ix.Mods {
		if packageBase(strings.ToLower(m.PackageID)) != base || !st.Deployable(m) {
			continue
		}
		all = append(all, m)
		if listsVersion(m, mm) {
			listing = append(listing, m)
		}
	}
	pick := listing
	if len(pick) == 0 && len(all) == 1 {
		pick = all
	}
	if len(pick) == 0 {
		return ""
	}
	for _, m := range pick {
		if hash != "" && SameContent(m, hash) {
			return m.ID
		}
	}
	for _, m := range pick {
		if lineage != "" && m.LineageID == lineage {
			return m.ID
		}
	}
	return pick[0].ID
}

// listsVersion says whether m's About.xml lists the game version mm.
func listsVersion(m *store.Mod, mm string) bool {
	for _, v := range strings.Fields(strings.ReplaceAll(m.SupportedVersions, ",", " ")) {
		if v == mm {
			return true
		}
	}
	return false
}

// LinkedFrom says where a list's copy the game does not see is linked from when the list
// is saved or launched (09 §3): "1.6's Mods folder", "the SteamCMD folder"; "" for a copy
// the game sees. An import names it per Mod (07 §7.1).
func LinkedFrom(st *LoadoutState, m *store.Mod) string {
	game, folder := LinkedFromParts(st, m)
	if game != "" {
		return game + "'s Mods folder"
	}
	return folder
}

// LinkedFromParts is LinkedFrom for a translated text: the other game's name (its Mods
// folder), or else one of the fixed folder phrases, or "the folder <label>".
func LinkedFromParts(st *LoadoutState, m *store.Mod) (game, folder string) {
	if m == nil || !st.Deployable(m) {
		return "", ""
	}
	switch {
	case m.Kind == source.Elsewhere:
		return strings.TrimPrefix(m.SourceLabel, "local-"), ""
	case m.Kind == source.SteamCMD:
		return "", "the SteamCMD folder"
	case m.SourceLabel == LockLabel:
		return "", "the lock library"
	case m.SourceLabel == MonitorLabel:
		return "", "the Archo Monitor folder"
	case m.SourceLabel == SubscribedLabel:
		return "", "the subscriptions folder"
	}
	return "", "the folder " + m.SourceLabel
}

// ImportLinked names, as "<name> (<packageId>) linked from <where>", the entries of an
// imported list that are copies the game does not see (LinkedFrom).
func ImportLinked(st *LoadoutState, list loadout.List) []string {
	var out []string
	for _, e := range list {
		m := st.Ix.ByID[e.Instance]
		if from := LinkedFrom(st, m); from != "" {
			out = append(out, fmt.Sprintf("%s (%s) linked from %s", m.DisplayName(), m.PackageID, from))
		}
	}
	return out
}

// KeptOfficial is how many entries at the head of ImportedEntries come from the current
// plan, not from the list (a preview counts the list's own).
func KeptOfficial(st *LoadoutState, il *ImportedList) int { return len(keptOfficial(st, il)) }

// keptOfficial is the official content an import that names none keeps (a Workshop
// collection or a list of workshop links cannot name Core and the DLCs, 07 §7.1): what
// the current plan has enabled, else the installed Core. Workshop IDs never stand for
// official content, so the list's packageIds tell.
func keptOfficial(st *LoadoutState, il *ImportedList) loadout.List {
	if slices.ContainsFunc(il.Tokens, func(t string) bool { return order.IsOfficial(strings.TrimSuffix(t, "_steam")) }) {
		return nil
	}
	var out loadout.List
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil && m.Kind == source.Official {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		if core, _ := st.Reg.FromTokens([]string{"ludeon.rimworld"}); len(core) == 1 && core[0].Instance != "" {
			out = core
		}
	}
	return out
}

// SameContent says whether m's content hash is hash (a RimArcho list's entry).
func SameContent(m *store.Mod, hash string) bool { return hex.EncodeToString(m.SnapHash) == hash }

// sameContentCopy is a live copy of pkg with that content the game can load ("" for none).
func sameContentCopy(st *LoadoutState, pkg, hash string) string {
	for _, m := range st.Ix.Mods {
		if m.Status == identity.Live && m.PackageID == pkg && SameContent(m, hash) && st.Reg.Loadable(m.ID) {
			return m.ID
		}
	}
	return ""
}

// MergedEntries keeps the workspace list and adds the imported list's installed mods it
// lacks. Each goes after the nearest mod before it in the imported list that is already
// in the list (else before the nearest one after it, else at the end), so the imported
// order is kept around what is there.
func MergedEntries(st *LoadoutState, il *ImportedList) loadout.List {
	return mergeEntries(st, il, nil)
}

// mergeEntries is MergedEntries adding only the entries keep accepts (nil: all). A package the
// list names already is not added again: another copy of it stays, and an entry that had no
// installed copy gets the one added.
func mergeEntries(st *LoadoutState, il *ImportedList, keep func(loadout.Entry) bool) loadout.List {
	imported, _ := ImportedEntries(st, il)
	imported = imported[KeptOfficial(st, il):] // the plan's own; neighbours come from the list
	out := st.List.Clone()
	for i, e := range imported {
		if e.Instance == "" || out.Index(e.Instance) >= 0 || (keep != nil && !keep(e)) {
			continue
		}
		if m := st.Ix.ByID[e.Instance]; m != nil {
			if twinOf(st, out, m) != nil {
				continue
			}
			var in bool
			if out, _, in = takeMissing(st, out, m, -1); in {
				continue
			}
		}
		at := len(out)
		found := false
		for j := i - 1; j >= 0 && !found; j-- {
			if p := imported[j]; p.Instance != "" {
				if k := out.Index(p.Instance); k >= 0 {
					at, found = k+1, true
				}
			}
		}
		for j := i + 1; j < len(imported) && !found; j++ {
			if p := imported[j]; p.Instance != "" {
				if k := out.Index(p.Instance); k >= 0 {
					at, found = k, true
				}
			}
		}
		out = append(out[:at], append(loadout.List{e}, out[at:]...)...)
	}
	return out
}

// RentryEdit is where a Rentry page's text is read (%s is the page's id): its edit page,
// whose text box holds the page's Markdown. Rentry's /raw needs an access code and answers
// 200 with a page that says so.
var RentryEdit = "https://rentry.co/%s/edit"

// rentryTextRe is the edit page's text box (name="text"; the metadata box is another).
var rentryTextRe = regexp.MustCompile(`(?s)<textarea\b[^>]*\bname="text"[^>]*>(.*?)</textarea>`)

// rentryText is the Markdown a Rentry edit page holds, unescaped; a body that is not such a
// page is taken as the text itself.
func rentryText(b []byte) []byte {
	m := rentryTextRe.FindSubmatch(b)
	if m == nil {
		return b
	}
	return []byte(strings.TrimPrefix(html.UnescapeString(string(m[1])), "\n"))
}

var rentryLinkRe = regexp.MustCompile(`^https?://(?:www\.)?rentry\.(?:co|org)/([A-Za-z0-9_\-]+)/?(?:(?:raw|edit)/?)?$`)

// RentryID returns the page id of a Rentry link ("" when it is not one).
func RentryID(s string) string {
	if m := rentryLinkRe.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
		return m[1]
	}
	return ""
}

// ReadRentry reads a mod list RimSort published on Rentry (uses the network).
func (a *App) ReadRentry(link string) (*ImportedList, error) {
	id := RentryID(link)
	if id == "" {
		return nil, fmt.Errorf("%q is not a Rentry link", link)
	}
	req, err := http.NewRequest("GET", fmt.Sprintf(RentryEdit, id), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := a.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("Rentry unreachable: %v", shortErr(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Rentry answered %s: open the page, copy the list and paste it here", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	l, err := ParseList(rentryText(b))
	if err != nil {
		return nil, err
	}
	if len(l.Tokens) == 0 && len(l.WorkshopOnly) == 0 {
		return nil, errors.New("the Rentry page has no mod list")
	}
	return l, nil
}

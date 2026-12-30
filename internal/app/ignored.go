package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Kinds of IgnoredEntry: what the player stopped (16 §2.4) and Settings › ignored warnings
// lists, to restore (16 §2.14).
const (
	IgnoredProblem   = "problem"   // a finding ignored until its Mod changes (finding_ignore, 05 §4.2)
	IgnoredDismissed = "dismissed" // a Can it run item hidden until it changes (needs.dismissed)
	IgnoredVersion   = "version"   // a Mod's version reminder muted for one game version (version_mute)
	IgnoredRule      = "rule"      // an ignore rule: a load-order requirement sorting leaves out (08 §2.2)
)

// IgnoredEntry is one thing the player stopped. ID is what RestoreIgnored takes: i:<n> (an
// ignore record), d:<hex> (a dismissed item), v:<game version>:<package> (a version mute),
// r:<n> (an ignore rule), b:<Instance ID> (an ignored "N updates behind"),
// s:<Instance ID> (content an update removed that saves use).
type IgnoredEntry struct {
	ID   string    `json:"id"`
	Kind string    `json:"kind"`
	Code string    `json:"code,omitempty"` // a finding's code
	Env  string    `json:"env,omitempty"`  // its Game Config's name; "" for every Game Config
	Mod  string    `json:"mod,omitempty"`  // the Mod it is about, by name
	What string    `json:"what"`           // what the warning said
	At   time.Time `json:"at,omitempty"`   // when; zero when not recorded (mutes before 1.1.9)
	Gone bool      `json:"gone,omitempty"` // a finding no longer reported (its ignore waits)
	// About: "link" (a game link) or "pack" (a pack's warning) for an ignore with no Mod.
	About string `json:"about,omitempty"`
	// Key is what the ignore is stored by (a rule's target, a finding's code and key): for
	// an agent and a hover, never a row's text.
	Key string `json:"key,omitempty"`
	// Mods are the Mods an ignore rule or a finding no longer reported is about, in the
	// order Format names them; Args holds their English text.
	Mods []IgnoredMod `json:"mods,omitempty"`
	// Format and Args are What's parts, for the interface to say in its language ("" when
	// What is a finding's claim).
	Format string   `json:"-"`
	Args   []string `json:"-"`
	Keys   []int    `json:"-"` // a hidden item's Args that are interface texts (l10ndata.Wording)
	// Names are the Mods' names in What when the current problems say it (a finding's
	// claim), for the window to set apart (16 §2.14 "Ignored warnings").
	Names []string `json:"names,omitempty"`
}

// IgnoredMod is a Mod an ignore names: its name, and whether it is installed. A Mod no
// longer installed keeps the name last seen, or steamDB's; Name is "" when neither knows it.
type IgnoredMod struct {
	Name      string `json:"name,omitempty"`
	Package   string `json:"package,omitempty"`
	Installed bool   `json:"installed"`
}

// Text is the Mod in English: its name, "(not installed)" after one that is gone, or "a
// Mod that is not installed" when its name is not known either (never its id).
func (m IgnoredMod) Text() string {
	switch {
	case m.Installed && m.Name != "":
		return m.Name
	case m.Name != "":
		return m.Name + " (not installed)"
	}
	return "a Mod that is not installed"
}

// Ignored is everything the player stopped, in every Game Config, newest first. An ignore
// whose Mod has changed since is over (the warning is back on Can it run) and not listed.
func (a *App) Ignored() ([]IgnoredEntry, error) {
	envs, err := a.Store.Envs()
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, e := range envs {
		names[e.ID] = e.Name
	}
	cur := ""
	if e, err := a.Store.CurrentEnv(); err == nil && e != nil {
		cur = e.ID
	}
	claims := a.ignoredClaims()
	var out []IgnoredEntry
	all, err := a.Store.AllIgnores()
	if err != nil {
		return nil, err
	}
	for envID, rows := range all {
		for _, g := range rows {
			e := IgnoredEntry{ID: fmt.Sprintf("i:%d", g.ID), Kind: IgnoredProblem, Code: g.Code, Key: g.Code + " " + g.Key, Env: names[envID], At: g.CreatedAt}
			if g.LineageID != "" {
				e.Mod = a.Store.LineageName(g.LineageID)
			}
			if w := ignoredWarningWhat(g); w.what != "" {
				e.What, e.Format, e.Args, e.About = w.what, w.format, w.args, w.about // a pack's warning or a game link, said shortly
				if w.about == "link" {                                                // the Game Config whose Mods/ holds it, the path as on disk
					e.Args[0] = linkPathOnDisk(e.Args[0])
					e.What = fmt.Sprintf(e.Format, e.Args[0])
					if n := linkEnvName(envs, e.Args[0]); n != "" {
						e.Env = n
					}
				}
			} else if c, ok := claims[g.LineageID+"|"+g.Code+"|"+g.Key]; ok && envID == cur && g.Code != "order.violated" {
				e.What, e.Format, e.Args, e.Names = c.what, c.format, c.args, c.names
			} else {
				// not in the current list's problems: said from what it is stored by, never
				// as its code and key
				// an order warning still reported is said by its two Mods too: the claim's
				// "but is at 9, before 10" is English only (1.1.10 recheck R3)
				_, still := claims[g.LineageID+"|"+g.Code+"|"+g.Key]
				e.Gone = envID == cur && !still
				t, mods := a.ignoredFindingWhat(g)
				e.What, e.Format, e.Args, e.Mods = t.what, t.format, t.args, mods
			}
			out = append(out, e)
		}
	}
	rest, err := a.IgnoredOthers()
	if err != nil {
		return nil, err
	}
	out = append(out, rest...)
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// IgnoredOthers is what Ignored lists besides ignored findings: hidden items, version mutes
// and ignore rules. It reads no problem set (problems --ignored counts them).
func (a *App) IgnoredOthers() ([]IgnoredEntry, error) {
	envs, err := a.Store.Envs()
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, e := range envs {
		names[e.ID] = e.Name
	}
	var out []IgnoredEntry
	for _, d := range a.DismissedList() {
		e := IgnoredEntry{ID: "d:" + strings.TrimPrefix(d.ID, "need:"), Kind: IgnoredDismissed, Env: names[d.Env], What: d.Text, At: d.At}
		if w, ok := d.Wording(); ok { // said in English here; the window says it in its language
			e.What, e.Format, e.Args, e.Keys = w.English(), w.Format, w.Args, w.Keys
		}
		out = append(out, e)
	}
	mutes, err := a.Store.AllVersionMutes()
	if err != nil {
		return nil, err
	}
	at := a.versionMuteTimes()
	for mm, pkgs := range mutes {
		for pkg := range pkgs {
			e := IgnoredEntry{ID: "v:" + mm + ":" + pkg, Kind: IgnoredVersion, Mod: a.Store.PackageName(pkg), What: mm}
			if e.Mod == "" {
				e.Mod = pkg
			}
			if t := at[mm+"|"+pkg]; t > 0 {
				e.At = time.Unix(t, 0).UTC()
			}
			out = append(out, e)
		}
	}
	out = append(out, a.ignoredBehindEntries()...)
	out = append(out, a.ignoredSaveLossEntries()...)
	// rules are shared by every Game Config: listed once
	rules, err := a.Store.Rules(store.Shared)
	if err != nil {
		return nil, err
	}
	for _, r := range rules {
		if r.Kind == "ignore" {
			e := IgnoredEntry{ID: fmt.Sprintf("r:%d", r.ID), Kind: IgnoredRule, Key: r.Target, What: r.Target, At: r.Created}
			if t, mods := a.ignoredRuleWhat(r.Target); t.format != "" {
				e.What, e.Format, e.Args, e.Mods = t.what, t.format, t.args, mods
			}
			out = append(out, e)
		}
	}
	return out, nil
}

// ignoredClaims: what the current list's ignored findings say, by lineage|code|key, Mods by
// name. It reads the stored problem set (PlanProblems, kept until something changes), never
// an analysis.
func (a *App) ignoredClaims() map[string]ignoredText {
	out := map[string]ignoredText{}
	p, err := a.CurrentPlan()
	if err != nil || p == nil {
		return out
	}
	ps, err := a.PlanProblems(p)
	if err != nil || ps.State == nil {
		return out
	}
	ix := ps.State.Ix
	name := func(id string) string {
		if m := ix.ByID[id]; m != nil {
			return m.Name
		}
		return id
	}
	add := func(f *finding.Finding) {
		lin := ""
		if m := ix.ByID[f.SubjectInstance()]; m != nil {
			lin = m.LineageID
		}
		var names []string
		t := ignoredText{what: finding.Expand(f.Claim, func(id string) string {
			n := name(id)
			names = append(names, n)
			return n
		})}
		switch {
		case f.Code == CodeCopyInTheWay && len(f.Evidence) > 0:
			t.format, t.args = "%s holds another copy of %s. RimArcho does not link the list's copy, and the game loads that folder.",
				[]string{strings.TrimSuffix(f.Evidence[0].Text, " (a folder)"), name(f.SubjectInstance())}
		case f.Code == CodeMonitorOther && len(f.Evidence) > 0:
			link, _, _ := strings.Cut(f.Evidence[0].Text, " → ")
			t.format, t.args = "%s is an Archo Monitor link this list does not use. The game loads it instead of the list's copy.", []string{link}
		case f.Code == CodeModsDuplicate && f.SubjectInstance() != "":
			t.format, t.args = "Mods/ holds %s twice", []string{name(f.SubjectInstance())}
		}
		if t.format != "" {
			names = append(names, name(f.SubjectInstance()))
		}
		t.names = names
		out[lin+"|"+f.Code+"|"+f.Key] = t
	}
	for _, pr := range ps.Ignored {
		add(pr.Finding)
	}
	// what Mods/ holds is not in the stored set (Problems adds it): read it here too, so its
	// ignores (a copy in the way, two copies in Mods/, a pack's links left) say what they were
	if extra, _, err := a.modsFindings(ps.State); err == nil {
		for _, f := range extra {
			add(f)
		}
	}
	return out
}

// RestoreIgnored brings back what these entries stopped (Ignored's IDs); all restores every
// one. Every ID is checked against the list first: one it does not hold is a RefError and
// nothing is restored. It reports how many it restored.
func (a *App) RestoreIgnored(ids []string, all bool) (int, error) {
	es, err := a.Ignored()
	if err != nil {
		return 0, err
	}
	listed := map[string]bool{}
	for _, e := range es {
		listed[e.ID] = true
	}
	if all {
		ids = ids[:0]
		for _, e := range es {
			ids = append(ids, e.ID)
		}
	}
	var todo []string
	for _, id := range ids {
		if !listed[id] {
			return 0, &RefError{Ref: id, Hint: "archo problems ignored lists what can be restored"}
		}
		if !slices.Contains(todo, id) {
			todo = append(todo, id)
		}
	}
	var dismissed []string
	for n, id := range todo {
		kind, rest, _ := strings.Cut(id, ":")
		var err error
		switch kind {
		case "i":
			k, _ := strconv.ParseInt(rest, 10, 64)
			_, err = a.Store.RemoveIgnoreID(k)
		case "d":
			dismissed = append(dismissed, "need:"+rest)
		case "v":
			mm, pkg, _ := strings.Cut(rest, ":")
			if err = a.Store.SetVersionMutes([]string{pkg}, mm, false); err == nil {
				err = a.stampVersionMutes([]string{store.VersionMuteKey(pkg)}, mm, false)
			}
		case "r":
			k, _ := strconv.ParseInt(rest, 10, 64)
			_, err = a.Store.RemoveRule(store.Shared, k)
		case "b":
			err = a.IgnoreBehind(rest, true)
		case "s":
			err = a.IgnoreSaveLoss(rest, true)
		}
		if err != nil {
			return n, err
		}
	}
	if len(dismissed) > 0 {
		if _, err := a.SetNeedsDismissed(dismissed, "", "", false); err != nil {
			return len(todo) - len(dismissed), err
		}
	}
	return len(todo), nil
}

// ignoredText is what an ignore stopped: in English, and as a format and its arguments.
type ignoredText struct {
	what, format, about string
	args                []string
	names               []string // the Mods' names in what (IgnoredEntry.Names)
}

func ignoredAs(about, format string, args ...string) ignoredText {
	a := make([]any, len(args))
	for i, v := range args {
		a[i] = v
	}
	return ignoredText{what: fmt.Sprintf(format, a...), format: format, args: args, about: about}
}

// ignoredWarningWhat says what an ignored pack warning or game link was (empty for others):
// pack|<name>@<build>|<part>|<text>, …|unloadable|<pkg>, …|<pkg> (packKey), or a path.
func ignoredWarningWhat(g *store.Ignore) ignoredText {
	switch {
	case strings.HasPrefix(g.Key, "pack|"):
		f := strings.SplitN(g.Key, "|", 4)
		if i := strings.LastIndex(f[1], "@"); i >= 0 { // pack|<name>@<build>|… (packKey)
			f[1] = f[1][:i]
		}
		switch {
		case len(f) == 4 && f[2] == "unloadable":
			return ignoredAs("pack", "Pack %s: the game would not load its copy of %s", f[1], f[3])
		case len(f) == 4:
			return ignoredAs("pack", "Pack %s: %s", f[1], f[3])
		case len(f) == 3:
			return ignoredAs("pack", "Pack %s: Mods/ holds another version of %s", f[1], f[2])
		}
	case strings.HasPrefix(g.Code, "mods.link-"):
		return ignoredAs("link", "Broken game link %s", g.Key)
	}
	return ignoredText{}
}

// linkEnvName is the Game Config whose game folder holds the Mods/ of link path ("" none).
func linkEnvName(envs []*env.Environment, path string) string {
	game := env.PathKey(filepath.Dir(filepath.Dir(path)))
	for _, e := range envs {
		if e.GameRoot != "" && (env.PathKey(e.GameRoot) == game || env.PathKey(realOrAbs(e.GameRoot)) == game) {
			return e.Name
		}
	}
	return ""
}

// linkPathOnDisk is a game link's path (a lower-cased key) as the disk spells it. A link a
// launch moved out of Mods/ (09 §3 "Broken links before a start") is spelt as its copy in
// _ArchoMovedLinks beside it (VM 2026-12-06 V1 bug 6: the moved link's name was lower-cased).
func linkPathOnDisk(path string) string {
	p := pathOnDisk(path)
	if _, err := os.Lstat(p); err == nil {
		return p
	}
	mods := filepath.Dir(p)
	ents, err := os.ReadDir(filepath.Join(filepath.Dir(mods), MovedLinksDir))
	if err != nil {
		return p
	}
	for _, de := range ents {
		if strings.EqualFold(de.Name(), filepath.Base(p)) {
			return filepath.Join(mods, de.Name())
		}
	}
	return p
}

// pathOnDisk is path (a lower-cased key) as the disk spells it, as far as its folders exist.
func pathOnDisk(path string) string {
	vol := filepath.VolumeName(path)
	parts := strings.FieldsFunc(path[len(vol):], func(r rune) bool { return r == '/' || r == 0x5c })
	cur := vol + string(filepath.Separator)
	if vol == "" {
		cur = string(filepath.Separator)
	}
	if len(vol) == 2 {
		cur = strings.ToUpper(vol) + string(filepath.Separator)
	}
	for i, part := range parts {
		ents, err := os.ReadDir(cur)
		if err != nil {
			return filepath.Join(append([]string{cur}, parts[i:]...)...)
		}
		name := part
		for _, de := range ents {
			if strings.EqualFold(de.Name(), part) {
				name = de.Name()
				break
			}
		}
		cur = filepath.Join(cur, name)
	}
	return cur
}

// ignoredMod names a Mod an ignore is about, by its lineage or else its packageId.
func (a *App) ignoredMod(lineage, pkg string) IgnoredMod {
	m := IgnoredMod{Package: pkg}
	if lineage != "" {
		m.Name, m.Installed = a.Store.LineageName(lineage), a.Store.LineageInstalled(lineage)
		return m
	}
	if n, ok := a.Store.InstalledPackageName(pkg); ok {
		m.Name, m.Installed = n, true
		if m.Name == "" {
			m.Name = pkg // installed with no name: the game shows its packageId too
		}
		return m
	}
	if m.Name = a.Store.PackageName(pkg); m.Name == "" {
		if w, ok := a.WorkshopFor(pkg); ok {
			m.Name = w.Name
		}
	}
	return m
}

// ignoredSays is an ignore's text from a format with Mods for its %s.
func ignoredSays(format string, mods ...IgnoredMod) (ignoredText, []IgnoredMod) {
	args := make([]string, len(mods))
	for i, m := range mods {
		args[i] = m.Text()
	}
	return ignoredAs("", format, args...), mods
}

// ignoredRuleWhat says what an ignore rule (08 §2.2, stored form) stops in the words Can it
// run used for it: "<A> should load after <B>" for a declared or community order, whichever
// way the declaration runs. Empty for a target it cannot read.
func (a *App) ignoredRuleWhat(target string) (ignoredText, []IgnoredMod) {
	p := strings.Split(target, ":")
	byLin := func(l string) IgnoredMod { return a.ignoredMod(l, "") }
	byPkg := func(pkg string) IgnoredMod { return a.ignoredMod("", pkg) }
	after := func(owner IgnoredMod, field, pkg string) (ignoredText, []IgnoredMod) {
		switch strings.ToLower(field) {
		case "loadbefore", "forceloadbefore": // the other Mod should come after it
			return ignoredSays("%s should load after %s", byPkg(pkg), owner)
		case "loadafter", "forceloadafter", "dependency":
			return ignoredSays("%s should load after %s", owner, byPkg(pkg))
		}
		return ignoredText{}, nil
	}
	switch {
	case p[0] == "decl" && len(p) == 4:
		return after(byLin(p[1]), p[2], p[3])
	case p[0] == "official" && len(p) == 2:
		return ignoredSays("%s should load after Core and the DLCs", byLin(p[1]))
	case p[0] == "contested" && len(p) == 3:
		return ignoredSays("%s and %s change the same game data", byLin(p[1]), byLin(p[2]))
	case p[0] == "community" && len(p) == 4 && p[3] == "" && strings.EqualFold(p[2], "loadtop"):
		return ignoredSays("%s should load first", byPkg(p[1]))
	case p[0] == "community" && len(p) == 4 && p[3] == "" && strings.EqualFold(p[2], "loadbottom"):
		return ignoredSays("%s should load last", byPkg(p[1]))
	case p[0] == "community" && len(p) == 4:
		return after(byPkg(p[1]), p[2], p[3])
	}
	return ignoredText{}, nil
}

// ignoredFindingWhat says an ignored finding the current problems do not hold (another
// Game Config's, or one no longer reported): an order warning by its two Mods, any other as
// a warning about its Mod.
func (a *App) ignoredFindingWhat(g *store.Ignore) (ignoredText, []IgnoredMod) {
	if from, to, ok := strings.Cut(g.Key, ">"); ok && g.Code == "order.violated" { // key <from>><to>: to loads after from
		return ignoredSays("%s should load after %s", a.ignoredMod("", to), a.ignoredMod("", from))
	}
	if g.LineageID != "" {
		return ignoredSays("a warning about %s", a.ignoredMod(g.LineageID, ""))
	}
	return ignoredAs("", "a warning about this list"), nil
}

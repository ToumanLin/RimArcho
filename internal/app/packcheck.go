package app

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

type PackCheckItem struct {
	Part  string   `json:"part"` // game, dlc, mods
	Level string   `json:"level"`
	Text  string   `json:"text"`
	Names []string `json:"names,omitempty"`
}

// PackCheck compares recorded requirements with one environment. Content problems
// are supplied by verification; this comparison never walks the copies.
type PackCheck struct {
	Items    []PackCheckItem `json:"items"`
	PackGame string          `json:"packGame"`
	Game     string          `json:"game"`
	key      string          // packKey: what its items' ignores are keyed under
}

func (c *PackCheck) Blocked() bool { return len(c.Errors()) != 0 }

// MissingDLC: the pack needs DLC this game does not have.
func (c *PackCheck) MissingDLC() bool {
	for _, it := range c.Items {
		if it.Part == "dlc" && it.Level == finding.Error {
			return true
		}
	}
	return false
}

func (c *PackCheck) Errors() []string {
	var texts []string
	if c != nil {
		for _, item := range c.Items {
			if item.Level == finding.Error {
				texts = append(texts, item.Text)
			}
		}
	}
	return texts
}

func installedOfficial(mods []*store.Mod) []*store.Mod {
	var out []*store.Mod
	for _, m := range mods {
		if m.Kind == source.Official && m.Status == identity.Live {
			out = append(out, m)
		}
	}
	return out
}

func (a *App) CheckPack(p *Pack, e *env.Environment, problems []PackProblem) *PackCheck {
	c := &PackCheck{PackGame: p.Game, key: packKey(p, "")}
	add := func(part, level, text string, names []string) {
		c.Items = append(c.Items, PackCheckItem{Part: part, Level: level, Text: text, Names: names})
	}
	if e == nil {
		add("game", finding.Info, "No game selected", nil)
	} else {
		c.Game, c.key = e.GameVersion, packKey(p, e.GameVersion)
		pv, gv := env.ParseVersion(p.Game), env.ParseVersion(e.GameVersion)
		same, known := pv.SameBuild(gv)
		switch {
		case pv.Short() != "" && gv.Short() != "" && pv.Short() != gv.Short():
			add("game", finding.Error, fmt.Sprintf("Built for %s · this game is %s", pv.Full, gv.Full), nil)
		case !known:
			add("game", finding.Info, "build not recorded", nil)
		case !same:
			add("game", finding.Warning, fmt.Sprintf("Built for %s · this game is %s", pv.Full, gv.Full), nil)
		}
		mods, err := a.Store.Mods(e.GameID)
		if err != nil {
			add("dlc", finding.Error, "cannot read installed official content: "+err.Error(), nil)
		} else {
			installed := map[string]string{}
			for _, m := range installedOfficial(mods) {
				installed[strings.ToLower(m.PackageID)] = m.DisplayName()
			}
			unscanned := len(installed) == 0 && e.GameRoot != ""
			if unscanned { // what stands in the game's Data folder
				for _, x := range officialByFolder(e.GameRoot) {
					installed[x.Missing] = x.Missing
				}
			}
			wanted := map[string]bool{}
			var missing, extra []string
			for _, entry := range p.Entries {
				if !entry.Official {
					continue
				}
				pkg := strings.ToLower(entry.PackageID)
				if wanted[pkg] {
					continue
				}
				wanted[pkg] = true
				if _, ok := installed[pkg]; !ok {
					name := entry.Name
					if name == "" {
						name = entry.PackageID
					}
					missing = append(missing, name)
				}
			}
			for pkg, name := range installed {
				if !unscanned && pkg != "ludeon.rimworld" && !wanted[pkg] {
					extra = append(extra, name)
				}
			}
			sort.Strings(missing)
			sort.Strings(extra)
			if len(missing) > 0 {
				add("dlc", finding.Error, "missing DLC: "+strings.Join(missing, ", "), missing)
			}
			if len(extra) > 0 {
				add("dlc", finding.Info, "installed DLC not used by the pack: "+strings.Join(extra, ", "), extra)
			}
		}
	}
	for _, problem := range problems {
		name := problem.Name
		if name == "" {
			name = problem.Folder
		}
		if name == "" {
			name = problem.PackageID
		}
		add("mods", finding.Error, fmt.Sprintf("copy could not be verified: %s (%s)", name, problem.Why), []string{name})
	}
	return c
}

func (c *PackCheck) missingMods(entries []PackEntry) {
	if len(entries) == 0 {
		return
	}
	var names []string
	for _, e := range entries {
		name := e.Name
		if name == "" {
			name = e.PackageID
		}
		names = append(names, name)
	}
	c.Items = append(c.Items, PackCheckItem{Part: "mods", Level: finding.Warning, Text: "mods not installed: " + strings.Join(names, ", "), Names: names})
}

// CodePackCheck: what a pack's check finds against this game (wrong game version, missing
// DLC, a copy that cannot be verified, a copy the game would not load). A pack launch goes
// past it with a warning (09 §2, 10 §3); the player may ignore it for the pack.
const CodePackCheck = "pack.check"

// packKey starts the keys of a pack's ignores: pack|<name>@<build>, where the build is the
// pack's creation time and revision and the game's version, so an ignore holds until the
// pack or the game changes (16 §2.5).
func packKey(p *Pack, game string) string {
	return fmt.Sprintf("pack|%s@%d.%d.%s", strings.ToLower(p.Name), p.Created.Unix(), p.Revision, strings.ToLower(game))
}

// packCheckKey keys an item's ignore: the pack's key, the part and what it says (English).
func packCheckKey(c *PackCheck, it PackCheckItem) string {
	return c.key + "|" + it.Part + "|" + it.Text
}

// packRisk says plainly what may go wrong when a pack launches past a check item.
func packRisk(part string) string {
	switch part {
	case "game":
		return "its Mods were made for that version and may not load, or may log errors"
	case "dlc":
		return "the Mods that need it will not load, and a save made without it loses that content"
	case "mods":
		return "the copy may be damaged or changed; the game may fail to load it"
	}
	return "the game may not run the pack as it was built"
}

// packCheckWarnings are the check's errors as the launch's warnings.
func packCheckWarnings(pack string, c *PackCheck) []Warning {
	var out []Warning
	if c == nil {
		return nil
	}
	for _, it := range c.Items {
		if it.Level == finding.Error {
			out = append(out, Warning{Code: CodePackCheck, Key: packCheckKey(c, it), Text: "pack " + pack + ": " + it.Text + ": " + packRisk(it.Part),
				Kind: WarnPackCheck, Args: []string{pack, it.Part, strings.Join(it.Names, ", "), c.PackGame, c.Game}, risky: it.Part == "game" || it.Part == "dlc"})
		}
	}
	return out
}

// PackCheckUnignored is c without the warnings and errors the player ignored for this pack
// in the current Game Config (16 §2.5): the pack page and the launch leave them out.
func (a *App) PackCheckUnignored(pack string, c *PackCheck) *PackCheck {
	e, err := a.Env()
	if c == nil || err != nil || e == nil {
		return c
	}
	ignores, err := a.Store.Ignores(e.ID)
	if err != nil {
		return c
	}
	gone := map[string]bool{}
	for _, g := range ignores {
		if g.Code == CodePackCheck {
			gone[g.Key] = true
		}
	}
	out := *c
	out.Items = nil
	for _, it := range c.Items {
		if (it.Level == finding.Error || it.Level == finding.Warning) && gone[packCheckKey(c, it)] {
			continue
		}
		out.Items = append(out.Items, it)
	}
	return &out
}

// IgnorePackCheck ignores, in one press and without a question, every warning and error
// the pack's check shows now (16 §2.5); Settings › ignored warnings lists and restores
// them. It returns how many it ignored.
func (a *App) IgnorePackCheck(pack string) (int, error) {
	p, err := a.ReadPack(pack)
	if err != nil {
		return 0, err
	}
	e, err := a.Env()
	if err != nil {
		return 0, err
	}
	if e == nil {
		return 0, errors.New("no Game Config is selected")
	}
	var rows []*store.Ignore
	c := a.PackCheckUnignored(pack, a.CheckPack(p, e, nil))
	for _, it := range c.Items {
		if it.Level == finding.Error || it.Level == finding.Warning {
			rows = append(rows, &store.Ignore{Code: CodePackCheck, Key: packCheckKey(c, it), CreatedAt: a.Now()})
		}
	}
	// and what a launch of it would warn about besides (a version in the way, a copy the
	// game would not load), read from a dry run. A broken game link is not the pack's: it is
	// ignored on Can it run, for every launch, not here.
	if r, err := a.launchPackWith(nil, pack, true, false); err == nil && r != nil {
		for _, w := range r.Warnings {
			if linkKind(w.Kind) {
				continue
			}
			if !slices.ContainsFunc(rows, func(g *store.Ignore) bool { return g.Code == w.Code && g.Key == w.Key }) {
				rows = append(rows, &store.Ignore{LineageID: w.Lineage, SnapshotID: w.Snap, Code: w.Code, Key: w.Key, CreatedAt: a.Now()})
			}
		}
	}
	return len(rows), a.Store.SetIgnores(e.ID, rows)
}

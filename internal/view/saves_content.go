package view

import (
	"slices"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
)

type SaveContent struct {
	Read      bool             `json:"read"`
	Stale     bool             `json:"stale,omitempty"` // read again for its content; a saves-read event follows
	Note      string           `json:"note,omitempty"`
	Defs      int              `json:"defs"`
	Totals    []SaveContentCat `json:"totals"`
	Mods      []SaveContentMod `json:"mods"`
	Unknown   *SaveContentCat  `json:"unknown,omitempty"`
	Unchecked []string         `json:"unchecked,omitempty"`
	Limits    []string         `json:"limits,omitempty"`
	Needs     *SaveNeeds       `json:"needs,omitempty"`
}

type SaveContentMod struct {
	Name      string           `json:"name"`
	PackageID string           `json:"packageId"`
	Library   string           `json:"library,omitempty"`
	Defs      int              `json:"defs"`
	Cats      []SaveContentCat `json:"cats"`
}

type SaveContentCat struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Count  int      `json:"count"`           // in the colony
	SetUp  int      `json:"setUp,omitempty"` // named by the save, only set up
	Uses   int      `json:"uses"`
	Names  []string `json:"names,omitempty"`
	Under  bool     `json:"under,omitempty"`
	Hidden int      `json:"hidden,omitempty"`
}

// SaveContentOf translates a selected-save content result without additional queries.
func SaveContentOf(c *app.SaveContentResult) *SaveContent {
	v := &SaveContent{Read: c.Read, Stale: c.Stale, Note: T(c.Note), Defs: c.Defs, Totals: []SaveContentCat{}, Mods: []SaveContentMod{}, Unchecked: c.Unchecked}
	if !c.Read {
		return v
	}
	for _, text := range app.ContentLimits {
		v.Limits = append(v.Limits, T(text))
	}
	for _, cat := range c.Totals {
		x := saveContentCat(cat)
		x.Names = nil
		v.Totals = append(v.Totals, x)
	}
	for _, m := range c.Mods {
		x := SaveContentMod{Name: m.Name, PackageID: m.PackageID, Library: m.Library, Defs: m.Defs, Cats: []SaveContentCat{}}
		for _, cat := range m.Cats {
			x.Cats = append(x.Cats, saveContentCat(cat))
		}
		v.Mods = append(v.Mods, x)
	}
	if c.Unknown != nil {
		x := saveContentCat(*c.Unknown)
		v.Unknown = &x
	}
	v.Needs = saveNeedsOf(c.Needs)
	return v
}

// saveContentCat counts what is in the colony, as the play review and `saves show
// --content` count (app.SaveContentCategory.InColony); SetUp is what the save only sets up.
func saveContentCat(c app.SaveContentCategory) SaveContentCat {
	n := c.InColony()
	v := SaveContentCat{Key: c.Key, Label: contentCategoryLabelN(c.Key, n), Count: n, SetUp: c.SetUp, Uses: c.Uses, Under: c.Under, Hidden: c.Hidden}
	v.Names = contentNames(c.Names, false)
	return v
}

// contentNames are the names in the colony, or (setUp) those the save only sets up.
func contentNames(ns []app.SaveContentName, setUp bool) []string {
	var out []string
	for _, n := range ns {
		if n.SetUp != setUp {
			continue
		}
		name := n.Name
		if n.Hidden {
			name = Tf("%s (hidden)", name)
		}
		if n.Inferred {
			name = Tf("%s (inferred)", name)
		}
		if n.Unclassified {
			name = Tf("%s (classification unknown)", name)
		}
		out = append(out, name)
	}
	return out
}

// contentCategoryOne is a category's label for a count of one ("1 faction", not "1 factions");
// categories whose name has no plural are left out.
var contentCategoryOne = map[string]string{
	"factions": "faction", "races": "humanlike race", "animals": "animal", "mechanoids": "mechanoid",
	"creatures": "other creature", "buildings": "building", "weapons": "weapon", "plants": "plant",
	"items": "item", "research": "research project", "events": "event", "quests": "quest",
	"xenotypes": "xenotype or gene", "abilities": "ability", "hediffs": "health condition", "traits": "trait",
	"recipes": "recipe", "biomes": "biome", "storytellers": "storyteller", "scenarios": "scenario",
}

// contentCategoryLabelN is the label shown after a count.
func contentCategoryLabelN(key string, n int) string {
	if one, ok := contentCategoryOne[key]; ok && n == 1 {
		return T(one)
	}
	return contentCategoryLabel(key)
}

func contentCategoryLabel(key string) string {
	switch key {
	case "factions":
		return T("factions")
	case "races":
		return T("humanlike races")
	case "animals":
		return T("Animals")
	case "mechanoids":
		return T("Mechanoids")
	case "creatures":
		return T("other creatures")
	case "buildings":
		return T("buildings")
	case "weapons":
		return T("weapons")
	case "apparel":
		return T("apparel")
	case "plants":
		return T("plants")
	case "items":
		return T("items")
	case "terrain":
		return T("terrain")
	case "research":
		return T("research projects")
	case "events":
		return T("events")
	case "quests":
		return T("quests")
	case "xenotypes":
		return T("xenotypes and genes")
	case "culture":
		return T("culture")
	case "abilities":
		return T("abilities")
	case "hediffs":
		return T("health conditions")
	case "traits":
		return T("traits")
	case "recipes":
		return T("recipes")
	case "appearance":
		return T("Appearance")
	case "biomes":
		return T("biomes")
	case "storytellers":
		return T("storytellers")
	case "scenarios":
		return T("scenarios")
	case "unknown":
		return T("source not found")
	default:
		return T("other")
	}
}

// SaveNeeds is what the save needs of its Mods (12 §4.7, 16 §2.11 "Right"): the Mods
// grouped by what removing one costs, heaviest group first; empty groups are left out.
type SaveNeeds struct {
	Mods   int             `json:"mods"`           // the save's Mods, the game's own included
	Game   string          `json:"game,omitempty"` // Core and the DLC in the save, by name
	Groups []SaveNeedGroup `json:"groups"`
}

type SaveNeedGroup struct {
	Key   string        `json:"key"` // app.NeedBreaks …
	Label string        `json:"label"`
	Hint  string        `json:"hint"`
	Mods  []SaveNeedMod `json:"mods"`
}

type SaveNeedMod struct {
	Name      string         `json:"name"`
	PackageID string         `json:"packageId"`
	Library   string         `json:"library,omitempty"`
	Sum       string         `json:"sum,omitempty"` // what it holds, or why it is not checked
	Parts     []SaveNeedPart `json:"parts,omitempty"`
}

// SaveNeedPart is one kind of thing a Mod holds, with the names when there are any.
type SaveNeedPart struct {
	Label string   `json:"label"`
	Names []string `json:"names,omitempty"`
	More  int      `json:"more,omitempty"`
	// Quiet: what the save only sets up (research not begun, bills, what a quest may
	// bring), drawn muted after what is in the colony and left out of the summary.
	Quiet bool `json:"quiet,omitempty"`
}

func saveNeedsOf(needs []app.SaveNeed) *SaveNeeds {
	if len(needs) == 0 {
		return nil
	}
	v := &SaveNeeds{Mods: len(needs), Groups: []SaveNeedGroup{}}
	by := map[string][]app.SaveNeed{}
	var game []string
	for _, n := range needs {
		if n.Game {
			game = append(game, n.Name)
			continue
		}
		by[n.Verdict] = append(by[n.Verdict], n)
	}
	v.Game = strings.Join(game, T(", "))
	for _, key := range app.NeedOrder {
		ns := by[key]
		if len(ns) == 0 {
			continue
		}
		// heaviest first; Mods with nothing to weigh keep the save's order
		weight := func(n app.SaveNeed) [3]int {
			return [3]int{n.Colonists + n.Dead + n.World, len(n.Factions) + len(n.Classes) + len(n.Weather), n.Defs}
		}
		sort.SliceStable(ns, func(i, j int) bool {
			a, b := weight(ns[i]), weight(ns[j])
			for k := range a {
				if a[k] != b[k] {
					return a[k] > b[k]
				}
			}
			return false
		})
		g := SaveNeedGroup{Key: key, Label: needLabel(key), Hint: needHint(key)}
		for _, n := range ns {
			g.Mods = append(g.Mods, saveNeedMod(n))
		}
		v.Groups = append(v.Groups, g)
	}
	return v
}

func needLabel(key string) string {
	switch key {
	case app.NeedBreaks:
		return T("breaks the save")
	case app.NeedLoses:
		return T("Loses content")
	case app.NeedCare:
		return T("Remove with care")
	case app.NeedSafe:
		return T("Safe to remove")
	}
	return T("Could not check")
}

func needHint(key string) string {
	switch key {
	case app.NeedBreaks:
		return T("Removing one can stop the save loading: it holds the mod's pawns, factions or code")
	case app.NeedLoses:
		return T("The save loads without one, but its buildings, items, floors, biomes and the like are gone")
	case app.NeedCare:
		return T("The colony survives; some progress resets.")
	case app.NeedSafe:
		return T("Not used in this save.")
	}
	return T("Not installed, not analysed, or their content can't be read from a save, so nothing is known about them")
}

func neededBy(k int) string {
	if k == 1 {
		return T("Needed by 1 mod")
	}
	return Tf("Needed by %d mods", k)
}

// needSumParts bounds a Mod's one-line summary; the rest is in its parts.
const needSumParts = 3

func saveNeedMod(n app.SaveNeed) SaveNeedMod {
	m := SaveNeedMod{Name: n.Name, PackageID: n.PackageID, Library: n.Library}
	count := func(k int, one, many string) string {
		if k == 1 {
			return Tf("%d %s", k, T(one))
		}
		return Tf("%d %s", k, T(many))
	}
	if k := n.Colonists + n.Dead; k > 0 {
		l := count(k, "colonist", "colonists")
		if n.Dead > 0 {
			l = Tf("%s (%d dead)", l, n.Dead)
		}
		m.Parts = append(m.Parts, SaveNeedPart{Label: l})
	}
	if n.World > 0 {
		m.Parts = append(m.Parts, SaveNeedPart{Label: count(n.World, "world pawn", "world pawns")})
	}
	if k := len(n.Factions); k > 0 {
		m.Parts = append(m.Parts, SaveNeedPart{Label: Tf("%d %s", k, contentCategoryLabelN("factions", k)), Names: n.Factions})
	}
	if k := len(n.Classes); k > 0 {
		names := n.Classes[:min(k, app.OwnedDefNames)]
		m.Parts = append(m.Parts, SaveNeedPart{Label: count(k, "class", "classes"), Names: names, More: k - len(names)})
	}
	if len(n.Weather) > 0 {
		m.Parts = append(m.Parts, SaveNeedPart{Label: T("A map's weather"), Names: n.Weather})
	}
	if k := len(n.NeededBy); k > 0 {
		names := n.NeededBy[:min(k, app.OwnedDefNames)]
		m.Parts = append(m.Parts, SaveNeedPart{Label: neededBy(k), Names: names, More: k - len(names)})
	}
	var setUp SaveNeedPart
	for _, c := range n.Cats {
		// said above by the faction's name and by the colonists
		if c.Key == "factions" && len(n.Factions) > 0 || c.Key == "races" && n.Colonists+n.Dead+n.World > 0 {
			continue
		}
		if c.Key == "other" && len(n.Weather) > 0 {
			// its weather is said above; the rest of "other" stays
			c.Count -= len(n.Weather)
			c.Names = slices.DeleteFunc(slices.Clone(c.Names), func(x app.SaveContentName) bool { return slices.Contains(n.Weather, x.Name) })
			if c.Count <= 0 {
				continue
			}
		}
		// what is in the colony, counted as the play review counts it; what the save only
		// sets up goes on one quiet part after them (12 §3.2)
		x := saveContentCat(c)
		if x.Count > 0 {
			m.Parts = append(m.Parts, SaveNeedPart{Label: Tf("%d %s", x.Count, x.Label), Names: x.Names, More: max(0, x.Count-len(x.Names))})
		}
		setUp.More += c.SetUp
		setUp.Names = append(setUp.Names, contentNames(c.Names, true)...)
	}
	if setUp.More > 0 {
		k := setUp.More
		setUp.Label, setUp.Quiet = Tf("Only set up: %d", k), true
		setUp.Names = setUp.Names[:min(len(setUp.Names), app.OwnedDefNames)]
		setUp.More = k - len(setUp.Names)
		m.Parts = append(m.Parts, setUp)
	}
	if n.Verdict == app.NeedUnchecked {
		m.Sum = T(n.Why)
		if n.Why != app.NeedWhyDependent && n.Why != app.NeedWhyGrid {
			m.Parts = nil
		}
		return m
	}
	// the summary says what is in the colony; only set up, it says that
	var sum []string
	shown := m.Parts
	if k := len(shown); k > 1 && shown[k-1].Quiet {
		shown = shown[:k-1]
	}
	for i, p := range shown {
		if i == needSumParts {
			sum = append(sum, Tf("and %d more", len(shown)-needSumParts))
			break
		}
		sum = append(sum, p.Label)
	}
	m.Sum = strings.Join(sum, T(", "))
	return m
}

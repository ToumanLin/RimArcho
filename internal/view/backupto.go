package view

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/env"
)

// Where "backup" puts a copy (07 §5.2, 16 §2.9): the backup library, or the Mods folder of one
// of the player's games. The window asks each time, with the choice to remember it
// (setting backup.to); Settings › folders changes or clears it.

// BackupToSetting is the setting that remembers the destination.
const BackupToSetting = "backup.to"

// BackupLibrary is the backup library's destination ID; a game's is "mods:<Game Config ID>".
const BackupLibrary = "library"

// BackupTarget is one destination of a backup.
type BackupTarget struct {
	ID      string `json:"id"`                // "library" or "mods:<Game Config ID>"
	Label   string `json:"label"`             // the backup library, Mods folder of <Game Configs>
	Note    string `json:"note,omitempty"`    // the game version
	Path    string `json:"path"`              // the folder
	Kind    string `json:"kind"`              // the Mod library kind that backs up there (LibPin, PinModsKind)
	Current bool   `json:"current,omitempty"` // the current Game Config's game
}

// BackupChoice is the destinations and the one remembered ("" when the window asks).
type BackupChoice struct {
	Remembered string         `json:"remembered,omitempty"`
	Targets    []BackupTarget `json:"targets"`
}

// PinModsKind is the Mod library kind that backs up into the Mods folder of the game of the
// Game Config envID ("" the current one's): pin --into-mods --game.
func PinModsKind(envID string) string {
	if envID == "" {
		return LibPinMods
	}
	return LibPinMods + ":" + envID
}

// splitKind is a Mod library kind without its Game Config, and that Game Config.
func splitKind(kind string) (string, string) {
	if g, ok := strings.CutPrefix(kind, LibPinMods+":"); ok {
		return LibPinMods, g
	}
	return kind, ""
}

// BackupTargets are the backup library, then the Mods folder of each game folder the Game
// Configs use, once per folder: the current game's first, the others by name. A game is
// named by its Game Configs and its version.
func BackupTargets(a *app.App) BackupChoice {
	out := BackupChoice{Targets: []BackupTarget{{ID: BackupLibrary, Label: T("the backup library"), Path: a.LockDir(), Kind: LibPin}}}
	envs, err := a.Store.Envs()
	if err != nil {
		return out
	}
	cur, _ := a.Env()
	type game struct {
		key   string
		envs  []*env.Environment
		isCur bool
	}
	var games []*game
	byKey := map[string]*game{}
	for _, e := range envs {
		if e.GameRoot == "" {
			continue
		}
		k := env.PathKey(e.GameRoot)
		g := byKey[k]
		if g == nil {
			g = &game{key: k}
			byKey[k] = g
			games = append(games, g)
		}
		g.envs = append(g.envs, e)
		if cur != nil && e.ID == cur.ID {
			g.isCur = true
		}
	}
	slices.SortStableFunc(games, func(x, y *game) int {
		if x.isCur != y.isCur {
			if x.isCur {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(x.envs[0].Name), strings.ToLower(y.envs[0].Name))
	})
	for _, g := range games {
		// the current Game Config stands for its game, so a remembered game is the same
		// whichever of its Game Configs is current
		rep := g.envs[0]
		var names []string
		for _, e := range g.envs {
			names = append(names, e.Name)
			if cur != nil && e.ID == cur.ID {
				rep = e
			}
		}
		t := BackupTarget{ID: "mods:" + rep.ID, Label: Tf("Mods folder of %s", strings.Join(names, ", ")), Path: filepath.Join(rep.GameRoot, "Mods"),
			Kind: PinModsKind(rep.ID), Current: g.isCur}
		if v := env.MajorMinor(app.LiveGameVersion(rep)); v != "" {
			t.Note = Tf("RimWorld %s", v)
		}
		out.Targets = append(out.Targets, t)
	}
	out.Remembered = rememberedTarget(a, out.Targets, envs)
	return out
}

// rememberedTarget is the target ID backup.to names, matched by game folder ("" when it
// asks, or names a Game Config that is gone).
func rememberedTarget(a *app.App, ts []BackupTarget, envs []*env.Environment) string {
	v := cmds.Setting(a, BackupToSetting)
	if v == BackupLibrary {
		return v
	}
	id, ok := strings.CutPrefix(v, "mods:")
	if !ok {
		return ""
	}
	for _, e := range envs {
		if e.ID != id {
			continue
		}
		for _, t := range ts {
			if t.ID != BackupLibrary && env.PathKey(filepath.Dir(t.Path)) == env.PathKey(e.GameRoot) {
				return t.ID
			}
		}
	}
	return ""
}

// BackupKind is the kind "backup" runs without asking: the remembered destination's, or ""
// when there is none (the window asks; the terminal uses the backup library).
func BackupKind(a *app.App) string {
	c := BackupTargets(a)
	for _, t := range c.Targets {
		if t.ID == c.Remembered {
			return t.Kind
		}
	}
	return ""
}

// SetBackupTo remembers a destination (a target ID), or forgets it ("" or "ask").
func SetBackupTo(a *app.App, id string) error {
	if id == "" {
		id = "ask"
	}
	return cmds.SetSetting(a, BackupToSetting, id)
}

// backupToItem is Settings › folders' row of where backups go: ask each time, or one of
// BackupTargets.
func backupToItem(a *app.App) SettingItem {
	c := BackupTargets(a)
	it := SettingItem{Key: "folders.backup-to", Label: T("backup goes to"), Value: "ask", Edit: "choice",
		Choices: []string{"ask"}, ChoiceLabels: []string{T("ask each time")},
		Hover: T("where \"backup\" in the Mod library puts a copy: the backup library, or a game's Mods folder to edit it there"),
		Argv:  []string{"config", "set", BackupToSetting, "{}"}}
	if c.Remembered != "" {
		it.Value = c.Remembered
	}
	for _, t := range c.Targets {
		it.Choices = append(it.Choices, t.ID)
		label := t.Label
		if t.Note != "" {
			label += " (" + t.Note + ")"
		}
		it.ChoiceLabels = append(it.ChoiceLabels, label)
	}
	return it
}

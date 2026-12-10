package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// A backup version copied into the game's Mods folder (07 §5.2, PinOpts.IntoMods): a real
// folder the player can open and edit, named after the Mod so it is found by eye. It is
// the same kind of copy as one in the lock library (origin marker, same Lineage, the
// current list switches to it, settings carried on save and launch); only where it lives
// differs, and the game reads it without an _Archo_ link.

// MadeIntoMods is the note kind (store.Made) of a copy made into the game's Mods/.
const MadeIntoMods = "pin-mods"

// modsNameMax bounds the Mod-name part of the folder name, in characters: Mods/ is deep in
// the game folder, and the game builds file names from it (Config/Mod_<folder>_<class>.xml).
const modsNameMax = 80

// ModsCopyName is the folder a copy of m in the game's Mods/ gets: "<Mod name>-<Workshop
// ID>", or the name alone without a Workshop ID, as a valid Windows folder name. Characters
// Windows refuses become "_", runs of spaces one space; trailing dots and spaces go; an
// empty name falls back to the folder's; a device name (CON, NUL, COM1 …) and RimArcho's
// own link prefix get a prefix, so the folder is never taken for either.
func ModsCopyName(m *store.Mod) string {
	name := modsFolderText(m.Name)
	if name == "" {
		name = modsFolderText(filepath.Base(m.Rel))
	}
	if r := []rune(name); len(r) > modsNameMax {
		name = strings.TrimRight(string(r[:modsNameMax]), ". ")
	}
	if id := m.WorkshopID(); id != "" && !strings.HasSuffix(name, "-"+id) {
		if name == "" {
			return id
		}
		return name + "-" + id
	}
	if name == "" {
		name = "Mod"
	}
	if windowsDeviceName(name) || managedLink(name) || strings.HasPrefix(name, "!") {
		name = "Mod " + name
	}
	return name
}

// modsFolderText is s with what a Windows folder name cannot hold replaced.
func modsFolderText(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r < 32 || strings.ContainsRune(`<>:"/\|?*`, r):
			r = '_'
		case unicode.IsSpace(r):
			if space {
				continue
			}
			r = ' '
		}
		space = r == ' '
		b.WriteRune(r)
	}
	return strings.TrimRight(b.String(), ". ")
}

// windowsDeviceName: name (before any extension) is one Windows reserves.
func windowsDeviceName(name string) bool {
	base := strings.ToUpper(strings.TrimSpace(strings.SplitN(name, ".", 2)[0]))
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	return len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9'
}

// intoModsTarget is the folder and name a copy of m into the game's Mods/ goes to. It
// refuses a Mods/ RimArcho has not registered, a name already taken (never overwritten, no
// number added: the name is the player's way to find it), and another copy of the package
// the game would see in Mods/, since the game loads only one copy of a package from there.
func (a *App) intoModsTarget(st *LoadoutState, m *store.Mod, name string) (string, string, error) {
	return a.modsTarget(st.Ix, st.Aliases, m, name, "")
}

// modsTarget is intoModsTarget for the game of ix; game names that game's Game Config in
// the refusals when it is not the current one ("" when it is).
func (a *App) modsTarget(ix *Index, aliases map[string][]store.Alias, m *store.Mod, name, game string) (string, string, error) {
	if IsMonitor(m) {
		return "", "", errors.New("Archo Monitor is RimArcho's own Mod, which RimArcho links into the game and keeps up to date; it is not copied into Mods/")
	}
	where := "Mods/"
	if game != "" {
		where = game + ": Mods/"
	}
	local := ix.LocalSource()
	if local == nil || local.Root == "" {
		if game != "" {
			return "", "", fmt.Errorf("the Game Config %s has no Mods folder RimArcho knows; open it once so RimArcho reads its game", game)
		}
		return "", "", errors.New("this Game Config has no Mods folder RimArcho knows; add the game first")
	}
	root := local.Root
	if err := a.checkRoots(root); err != nil {
		return "", "", err
	}
	if name == "" {
		name = ModsCopyName(m)
	}
	if err := plainName(name); err != nil {
		return "", "", err
	}
	if _, err := os.Lstat(filepath.Join(root, name)); err == nil {
		return "", "", fmt.Errorf("%s%s already exists; RimArcho never overwrites it. Choose another name with --name", where, name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}
	if o := modsCopyIn(ix, aliases, local, m); o != "" {
		return "", "", fmt.Errorf("%s%s has the same package ID (%s); the game loads only one copy of a package from Mods/. Use that copy, or make the backup version in the backup library (without --into-mods)", where, o, m.PackageID)
	}
	return root, name, nil
}

// modsCopyIn names an entry of the Mods/ folder local that is a copy of m's package the
// game reads there ("" if none): a folder, or another tool's link. RimArcho's own _Archo_
// links are not counted: a save makes them from the list, and the list switches to the new
// copy.
func modsCopyIn(ix *Index, aliases map[string][]store.Alias, local *source.Source, m *store.Mod) string {
	pkg := packageBase(strings.ToLower(m.PackageID))
	if pkg == "" {
		return ""
	}
	for _, x := range ix.Mods {
		if x.Status != identity.Live || !x.TombstoneAt.IsZero() || packageBase(strings.ToLower(x.PackageID)) != pkg {
			continue
		}
		if x.SourceID == local.ID {
			return x.Rel
		}
		for _, al := range aliases[x.ID] {
			if al.SourceID == local.ID && !managedLink(al.Rel) {
				return al.Rel
			}
		}
	}
	return ""
}

// otherGameEnv is the Game Config game names (its name, ID or game version, as --env takes
// it) when its game folder is not cur's; nil when it is cur's game.
func (a *App) otherGameEnv(cur *env.Environment, game string) (*env.Environment, error) {
	all, err := a.Store.Envs()
	if err != nil {
		return nil, err
	}
	var te *env.Environment
	for _, e := range all {
		if e.ID == game {
			te = e
		}
	}
	if te == nil {
		if te, err = a.envNamed(game); err != nil {
			return nil, err
		}
		if te == nil {
			return nil, fmt.Errorf("no Game Config named %s (archo env list)", game)
		}
	}
	if te.ID == cur.ID || env.PathKey(te.GameRoot) == env.PathKey(cur.GameRoot) {
		return nil, nil
	}
	return te, nil
}

// pinIntoOtherGame copies res.From into the Mods/ of another game, te's (PinOpts.Game): the
// same checks, name, origin marker and note as a copy into the current game's Mods/; the
// copy gets its Lineage when te's folders are scanned, right after. te's lists are not
// changed: the copy is the player's to enable there.
func (a *App) pinIntoOtherGame(st *LoadoutState, res *PinResult, te *env.Environment, o PinOpts) error {
	tix, err := a.loadIndex(te)
	if err != nil {
		return err
	}
	_, aliases, _, _, err := a.registry(tix)
	if err != nil {
		return err
	}
	root, name, err := a.modsTarget(tix, aliases, res.From, o.Name, te.Name)
	if err != nil {
		return err
	}
	if res.Copy, err = a.copyLocal(st, res.From, root, name, o.Git, res.DryRun); err != nil {
		return err
	}
	if res.DryRun {
		return nil
	}
	if res.Scan, err = a.scanEnvironment(te, ScanOptions{}); err != nil {
		return err
	}
	if tix, err = a.loadIndex(te); err != nil {
		return err
	}
	if res.CopyMod = tix.ModAt(res.Copy.Dir); res.CopyMod != nil {
		return a.Store.SetMade(res.CopyMod.ID, &store.Made{Kind: MadeIntoMods, At: a.Now().UTC(), Reason: res.Reason})
	}
	return nil
}

// madeIntoMods: c is a copy RimArcho made into the game's Mods/ (its note says so).
func (a *App) madeIntoMods(st *LoadoutState, c *store.Mod) bool {
	if !c.Kind.GameMods() {
		return false
	}
	notes, err := a.Store.CopyNotes(st.Ix.Env.GameID, c.ID)
	if err != nil || notes[c.ID] == nil || notes[c.ID].Made == nil {
		return false
	}
	return notes[c.ID].Made.Kind == MadeIntoMods
}

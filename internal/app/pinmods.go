package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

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
	if IsMonitor(m) {
		return "", "", errors.New("Archo Monitor is RimArcho's own Mod, which RimArcho links into the game and keeps up to date; it is not copied into Mods/")
	}
	local := st.Ix.LocalSource()
	if local == nil || local.Root == "" {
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
		return "", "", fmt.Errorf("Mods/%s already exists; RimArcho never overwrites it. Choose another name with --name", name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}
	if o := st.modsCopyOf(local, m); o != "" {
		return "", "", fmt.Errorf("Mods/%s has the same package ID (%s); the game loads only one copy of a package from Mods/. Use that copy, or make the backup version in the backup library (without --into-mods)", o, m.PackageID)
	}
	return root, name, nil
}

// modsCopyOf names an entry of the Mods/ folder local that is a copy of m's package the
// game reads there ("" if none): a folder, or another tool's link. RimArcho's own _Archo_
// links are not counted: a save makes them from the list, and the list switches to the new
// copy.
func (st *LoadoutState) modsCopyOf(local *source.Source, m *store.Mod) string {
	pkg := packageBase(strings.ToLower(m.PackageID))
	if pkg == "" {
		return ""
	}
	for _, x := range st.Ix.Mods {
		if x.Status != identity.Live || !x.TombstoneAt.IsZero() || packageBase(strings.ToLower(x.PackageID)) != pkg {
			continue
		}
		if x.SourceID == local.ID {
			return x.Rel
		}
		for _, al := range st.Aliases[x.ID] {
			if al.SourceID == local.ID && !managedLink(al.Rel) {
				return al.Rel
			}
		}
	}
	return ""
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

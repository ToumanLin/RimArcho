package scan

import "github.com/ToumanLin/RimArcho/internal/env"

// The lists a declaration has for one game version, as the game reads them
// (ModMetaDataInternal.InitVersionedData, 08 §1.1): the version's entry in the *ByVersion
// list replaces the general list, even an empty entry; when the Mod lists no supported
// version with the game's major.minor, the entry of the newest supported version older than
// the game stands in; with neither, the general list. forceLoadBefore and forceLoadAfter
// have no by-version form. mm is "1.6"; "" (game version unknown) gives the general list.

// DependenciesFor is d's modDependencies for game version mm.
func (d *Decl) DependenciesFor(mm string) []Dependency {
	return pick(d, d.Dependencies, d.DependenciesByVersion, mm)
}

// LoadBeforeFor is d's loadBefore for game version mm.
func (d *Decl) LoadBeforeFor(mm string) []string {
	return pick(d, d.LoadBefore, d.LoadBeforeByVersion, mm)
}

// LoadAfterFor is d's loadAfter for game version mm.
func (d *Decl) LoadAfterFor(mm string) []string {
	return pick(d, d.LoadAfter, d.LoadAfterByVersion, mm)
}

// IncompatibleFor is d's incompatibleWith for game version mm.
func (d *Decl) IncompatibleFor(mm string) []string {
	return pick(d, d.IncompatibleWith, d.IncompatibleByVersion, mm)
}

func pick[T any](d *Decl, general []T, byVersion map[string][]T, mm string) []T {
	if mm == "" || len(byVersion) == 0 {
		return general
	}
	if l, ok := byVersion["v"+mm]; ok {
		return l
	}
	if fb := d.fallbackVersion(mm); fb != "" {
		if l, ok := byVersion["v"+fb]; ok {
			return l
		}
	}
	return general
}

// fallbackVersion is the newest supported version older than mm when d lists none with mm's
// major.minor (the game's fallbackVer), else "".
func (d *Decl) fallbackVersion(mm string) string {
	cur := env.ParseVersion(mm)
	if cur.Major < 0 || cur.Minor < 0 {
		return ""
	}
	best := env.Version{Major: -1, Minor: -1}
	for _, s := range d.SupportedVersions {
		v := env.ParseVersion(s)
		if v.Major < 0 || v.Minor < 0 {
			continue
		}
		if v.Major == cur.Major && v.Minor == cur.Minor {
			return ""
		}
		older := v.Major < cur.Major || v.Major == cur.Major && v.Minor < cur.Minor
		newer := v.Major > best.Major || v.Major == best.Major && v.Minor > best.Minor
		if older && newer {
			best = v
		}
	}
	return best.Short()
}

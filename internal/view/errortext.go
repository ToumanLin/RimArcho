package view

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

// errorFormat is one text of errors.json that has arguments; re is built when a text first
// holds its longest fixed part.
type errorFormat struct {
	key, fixed string
	re         func() *regexp.Regexp
}

var errorVerbRe = regexp.MustCompile(`%[sdqvw%]`)

// errorWords are errors in the command line's English (plan, lock library) and what the
// English interface says instead (16 §7.2).
var errorWords = map[string]string{
	"%s is already in the lock library (%s)":                                                       "%s is already in the backup library (%s)",
	"%s is not a locked version RimArcho made (archo pin %s creates one)":                          "%s is not a backup version RimArcho made (archo pin %s creates one)",
	"%s is not a locked version RimArcho made (only folders with .rimarcho/origin.json are moved)": "%s is not a backup version RimArcho made (only folders with .rimarcho/origin.json are moved)",
	"%s is not in Mods/; RimArcho moves nothing else into the lock library":                        "%s is not in Mods/; RimArcho moves nothing else into the backup library",
	"%s was copied into the game's Mods folder to be kept there; a new copy beside it would have the same package ID, which the game loads only once. Rename or move it first (archo pin %s --move-to-library), or make a copy of the upstream under another name": "%s was copied into the game's Mods folder to be kept there; a new copy beside it would have the same package ID, which the game loads only once. Rename or move it first (archo pin %s --move-to-library), or copy the original Mod under another name",
	"SteamCMD contains a registered game folder, mod folder or lock library; nothing removed":                  "SteamCMD contains a registered game folder, mod folder or backup library; nothing removed",
	"Workshop backup changed; plan unchanged":                                                                  "Workshop backup changed; list unchanged",
	"active plan changed; refresh history":                                                                     "current list changed; refresh history",
	"active plan changed; version kept as backup":                                                              "current list changed; version kept as backup",
	"Archo Monitor is already in the plan":                                                                     "Archo Monitor is already in the list",
	"plan names are at most 64 characters":                                                                     "list names are at most 64 characters",
	"plan names cannot contain control characters":                                                             "list names cannot contain control characters",
	"plan name %q starts with -":                                                                               "list name %q starts with -",
	"the Game Config has no plan yet":                                                                          "the Game Config has no list yet",
	"%s is in src:%s; only copies in a registered game's Mods/ move to the lock library":                       "%s is in src:%s; only copies in a registered game's Mods/ move to the backup library",
	"%q is not a version (v<n> or workspace; archo loadout log)":                                               "%q is not a version (v<n>; archo loadout log)",
	"%s is not pinned (no hidden workshop copy with a loadable copy beside it, and no copy made by archo pin)": "%s has no fixed version (no hidden workshop copy with a loadable copy beside it, and no copy made by archo pin)",
	"--add-to needs a plan":                                                                                    "--add-to needs a list",
	"cannot swap in %s: %s":                                                                                    "cannot switch to %s: %s",
	"checkout needs a saved version":                                                                           "name a saved version",
	"no plan %q (archo plan list)":                                                                             "no list %q (archo plan list)",
	"this Archo Monitor copy needs a link, and %s cannot hold one: %v (the Mods/ volume must support junctions, e.g. NTFS; FAT and exFAT cannot). Disable it in this plan: archo disable pkg:%s": "this Archo Monitor copy needs a link, and %s cannot hold one: %v (the Mods/ volume must support junctions, e.g. NTFS; FAT and exFAT cannot). Disable it in this list: archo disable pkg:%s",
	"plan:%s is the only plan; it cannot be removed":                                                       "plan:%s is the only list; it cannot be removed",
	"backup not indexed; plan unchanged":                                                                   "backup not indexed; list unchanged",
	"both Workshop copies are enabled; plan unchanged":                                                     "both Workshop copies are enabled; list unchanged",
	"moved to %s, but it is no longer recognised as a locked version":                                      "moved to %s, but it is no longer recognised as a backup version",
	"moving Mods/%s into the lock library: %w":                                                             "moving Mods/%s into the backup library: %w",
	"the lock library %s overlaps src:%s (%s); choose another folder with archo config set lock.dir <dir>": "the backup library %s overlaps src:%s (%s); choose another folder with archo config set lock.dir <dir>",
}

func init() { maps.Copy(enText, errorWords) }

// errorFormats are a language's, the most specific first ("%s is not a Workshop item (src:%s)"
// before "%s is not a Workshop item"). They are made at the first error shown, not at start.
var errorFormats sync.Map // *l10ndata.LocaleTable (nil: English) → []errorFormat

func errorFormatsOf(table *l10ndata.LocaleTable) []errorFormat {
	if v, ok := errorFormats.Load(table); ok {
		return v.([]errorFormat)
	}
	var out []errorFormat
	keys := slices.Collect(maps.Keys(errorWords)) // in English only these are said differently
	if table != nil {
		keys = table.Errors
	}
	for _, key := range keys {
		if !errorVerbRe.MatchString(key) {
			continue // T knows it whole
		}
		f := errorFormat{key: key, re: sync.OnceValue(func() *regexp.Regexp { return errorPattern(key) })}
		for _, part := range errorVerbRe.Split(key, -1) {
			if len(part) > len(f.fixed) {
				f.fixed = part
			}
		}
		out = append(out, f)
	}
	size := func(f errorFormat) int { return len(errorVerbRe.ReplaceAllString(f.key, "")) }
	slices.SortFunc(out, func(a, b errorFormat) int {
		return cmp.Or(size(b)-size(a), strings.Compare(a.key, b.key))
	})
	errorFormats.Store(table, out)
	return out
}

// errorPattern matches a whole text written with the format key; a wrapped reason may have
// several lines.
func errorPattern(key string) *regexp.Regexp {
	p := regexp.QuoteMeta(key)
	p = strings.NewReplacer("%q", `("(?:[^"\\]|\\.)*")`, "%d", `(-?\d+)`, "%s", "(.+?)", "%v", "(.+?)", "%w", "(.+?)", "%%", "%").Replace(p)
	return regexp.MustCompile("(?s)^" + p + "$")
}

// errorText says an error of app and its packages in the interface language. The error comes
// as finished English; its names, paths and other programs' words stay, a reason inside it
// that is known too is translated in turn.
func errorText(s string) (string, bool) {
	// A generated Mod's name follows a sentinel, which may itself contain ": ".
	// Split it before the first %s of the detail can swallow it.
	for _, head := range []string{"looks: rebuild refused", "generated by RimArcho"} {
		if tail, ok := strings.CutPrefix(s, head+": "); ok && selectedLocale.Load() != nil {
			return T(head) + T(": ") + Text(tail), true
		}
	}
	for _, f := range errorFormatsOf(selectedLocale.Load()) {
		if !strings.Contains(s, f.fixed) {
			continue
		}
		m := f.re().FindStringSubmatch(s)
		if m == nil {
			continue
		}
		args := make([]any, len(m)-1)
		for i, v := range m[1:] {
			args[i] = v
			if f.key == "pack verification failed:\n  %s" {
				// Each line names a Mod and its path before the reason (packProblemsError).
				lines := strings.Split(v, "\n  ")
				for j, line := range lines {
					if label, why, ok := strings.Cut(line, "): "); ok {
						lines[j] = label + "): " + Text(why)
					}
				}
				args[i] = strings.Join(lines, "\n  ")
			} else if t, ok := knownText(v); ok {
				args[i] = t
			}
		}
		format := strings.NewReplacer("%%", "%%", "%q", "%s", "%d", "%s", "%v", "%s", "%w", "%s").Replace(T(f.key))
		return fmt.Sprintf(format, args...), true
	}
	return s, false
}

// errorParts is an error of two parts, "what: why", when one of them is known: a reason
// behind words of its own ("Workshop 123: Steam not found"), or a sentinel before a detail
// ("not trashable: ..."). The other part stays. Only texts of errors.json count, never
// an interface string that a Mod's name may equal.
func errorParts(s string) (string, bool) {
	table := selectedLocale.Load()
	if table == nil {
		return s, false
	}
	// A build in progress appends the pack name to its sentinel.
	if head, name, ok := strings.Cut(s, " ("); ok && strings.HasSuffix(name, ")") && table.IsError(head) {
		return T(head) + " (" + name, true
	}
	for at := 0; ; {
		i := strings.Index(s[at:], ": ")
		if i < 0 {
			return s, false
		}
		i += at
		at = i + len(": ")
		head, tail := s[:i], s[at:]
		why, tailOK := errorText(tail)
		if table.IsError(tail) {
			why, tailOK = T(tail), true
		}
		if table.IsError(head) {
			if !tailOK {
				why, _ = knownText(tail)
			}
			return T(head) + T(": ") + why, true
		}
		if tailOK {
			return head + ": " + why, true
		}
	}
}

// ErrorText is an error as the window and the TUI show it, in the interface language: a
// command's usage line keeps its command, and a text already translated comes back as it is.
func ErrorText(s string) string {
	head, usage, ok := strings.Cut(s, "\nusage: ")
	if !ok {
		return Humanize(nil, s)
	}
	return Humanize(nil, head) + "\n" + T("usage: ") + usage
}

// CLIErrors is a command's output for the window's command panel and the TUI's command line:
// its "error: " lines and the usage line under one in the interface language, the rest as the
// command wrote it.
func CLIErrors(out string) string {
	if selectedLocale.Load() == nil || !strings.Contains(out, "error: ") {
		return out
	}
	lines := strings.Split(out, "\n")
	failed := false
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if rest, ok := strings.CutPrefix(l, "error: "); ok {
			// Pack errors list unreadable Mods or verification failures on indented lines.
			end := i + 1
			for end < len(lines) && strings.HasPrefix(lines[end], "  ") {
				end++
			}
			if end > i+1 && strings.HasSuffix(rest, ":") {
				if msg, found := errorText(rest + "\n" + strings.Join(lines[i+1:end], "\n")); found {
					lines[i], failed = T("error: ")+msg, true
					lines = slices.Delete(lines, i+1, end)
					continue
				}
			}
			lines[i], failed = T("error: ")+Humanize(nil, rest), true
		} else if rest, ok := strings.CutPrefix(l, "usage: "); ok && failed {
			lines[i] = T("usage: ") + rest
		}
	}
	return strings.Join(lines, "\n")
}

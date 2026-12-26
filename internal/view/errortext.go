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
	"SteamCMD contains a registered game folder, mod folder or lock library; nothing removed":              "SteamCMD contains a registered game folder, mod folder or backup library; nothing removed",
	"Workshop backup changed; plan unchanged":                                                              "Workshop backup changed; list unchanged",
	"active plan changed; refresh history":                                                                 "current list changed; refresh history",
	"active plan changed; version kept as backup":                                                          "current list changed; version kept as backup",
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
	p = strings.NewReplacer("%q", `("(?:[^"\\]|\\.)*")`, "%d", `(\d+)`, "%s", "(.+?)", "%v", "(.+?)", "%w", "(.+?)", "%%", "%").Replace(p)
	return regexp.MustCompile("(?s)^" + p + "$")
}

// errorText says an error of app and its packages in the interface language. The error comes
// as finished English; its names, paths and other programs' words stay, a reason inside it
// that is known too is translated in turn.
func errorText(s string) (string, bool) {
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
			if t, ok := knownText(v); ok {
				args[i] = t
			}
		}
		format := strings.NewReplacer("%%", "%%", "%q", "%s", "%d", "%s", "%v", "%s", "%w", "%s").Replace(T(f.key))
		return fmt.Sprintf(format, args...), true
	}
	return s, false
}

// CLIErrors is a command's output for the window's command panel and the TUI's command line:
// its "error: " lines in the interface language, the rest as the command wrote it.
func CLIErrors(out string) string {
	if selectedLocale.Load() == nil || !strings.Contains(out, "error: ") {
		return out
	}
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if rest, ok := strings.CutPrefix(l, "error: "); ok {
			lines[i] = T("error: ") + Humanize(nil, rest)
		}
	}
	return strings.Join(lines, "\n")
}

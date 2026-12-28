package view

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

func init() {
	enText["environment create failed"] = "WebView2 setup failed"
	enText["environment interface not available"] = "WebView2 interface not available"
}

type interfaceFormat struct {
	key string
	re  *regexp.Regexp
}

var interfaceFormats = []interfaceFormat{
	interfaceFormatFor("%d other game configs use this folder and will change too: %s"),
	interfaceFormatFor("only Game Config %s changes game folder; other Game Configs stay"),
	interfaceFormatFor("No other game config uses %s: its %d mod library records and analysis are removed; no files are deleted"),
}

// cliFormats are lines of the CLI's dry runs and refusals that the window shows in its
// confirmations and status line (VM rounds 12-02 and 12-03: English lines in the Chinese
// interface). Their arguments are translated in turn ("1 Workshop item").
var cliFormats = []string{
	// a log that is another Game Config's (app.CheckLogOwner), as the game log page's error
	"log belongs to Game Config %s", "log belongs to the game in %s, on a data folder no Game Config uses",
	"would unsubscribe %s", "would resubscribe %s", "would subscribe %s", "%d Workshop items",
	"Steam would delete %s", "Steam deletes %s",
	"RimArcho would move to the recycle bin before Steam re-downloads; local edits are lost: %s",
	"RimArcho moves to the recycle bin before Steam re-downloads; local edits are lost: %s",
	"%s keep it (the same copy). Affected game links are restored during the move.",
	// why a recording of the settings windows got none (app.recordNotBegun)
	app.RecordNone, app.RecordNoRecorder,
	// why a lag analysis or a recording was stopped (app/steamrefused.go)
	app.LagNotRun,
	"no game executable in %s", "%s has no program in Contents/MacOS", "install local: %s", "%d local Mods",
	"cannot move %s to the recycle bin (shell error %s)", // source.Trash: a file in the folder is in use
	// app.SteamUnavailable with the Steam worker's reason: a task's failure when Steam is closed
	"Steam is not available (%s)", "Steam API did not start; is Steam running and signed in?",
	"Steam API did not start (%s); is Steam running and signed in?",
	"restored %d", // archo problems unignore, Settings › ignored warnings' restore
	// usage held, forget and reset-id: Settings › accounts and network › privacy's ID row
	"the relay holds %d daily counts (%s to %s) and %d shared Mod facts under this install's ID; it keeps them %d days",
	"the relay deleted %d records under this install's ID; this install has a new ID",
	"new ID %s; what the relay holds under the old one is no longer linked to this install and expires on its own",
	"could not ask the feedback relay: %w", "feedback relay: %d %s", "could not reach the feedback relay (%s); try again later",
	// a pack check's reasons (app.CheckPack), as Settings › ignored warnings shows an ignored one
	"Built for %s · this game is %s", "Missing DLC: %s", "installed DLC not used by the pack: %s", "mods not installed: %s",
	// patch analysis claims (analyze/facts.go), counted
	"%d operations not simulated: their XPath takes too long on this list · effect unknown",
	"%d operations use mod-defined classes that cannot be simulated · effect unknown",
	// a backup's dry run (archo pin --dry-run) and locating a folder (archo folder set): the
	// details pane's confirmation and the status line (VM round 119-rest, zh)
	"would copy %s to %s", "files: %s (%s)", "directory located: %s",
	// why a batch enable left a copy out (the status line, without its finding code)
	"another copy with packageId %s in the same place wins (the game ignores this one); it loads %s",
	"another copy with packageId %s in the same place wins (the game ignores this one)",
}

func init() {
	for _, key := range cliFormats {
		interfaceFormats = append(interfaceFormats, interfaceFormatFor(key))
	}
}

func init() {
	for _, key := range []string{"Can't read where the link %s leads: %s. If another account's RimArcho made it, remove the Game Config %s here first, then uninstall.", "detach and reattach -> %s", "create link -> %s", "%s: only partly deleted (%s). Game links to it were removed. Delete the rest by hand.", "Couldn't write .rimarcho/origin.json in %s. Nothing was moved: %w", "The record couldn't follow the move. Nothing was moved: %w", "Copy of %s is incomplete. Nothing was moved.", "Copy of %s differs at %s. Nothing was moved.", "%s already exists. Nothing was moved.", "%s is not an exact copy of %s. Nothing was moved. If it isn't needed, move it out of Mods/ by hand.", "Can't tell which linked repository is the mod (%d: %s). Subscribe to it with archo subscribe git <repository>.", "Can't rule out an incoming link at %s: %s. Leave it in place and fix the check failure first.", "Moving or removing %s would break foreign link %s -> %s (%s). Detach it by hand first.", "Unfinished link operation: %s. Review archo links repair --all --dry-run first.", "Game running (pid %d). Close it before updating subscriptions.", "%s is not a page subscription. --from works only for page subscriptions.", "Included link is not a prefixed entry in the selected game scope: %s", "Old folder is in the recycle bin. Replacement remains at %s: %w", "Repository root has no About/About.xml · mod subfolders: %s", "Workshop %s: Steam did not confirm the subscription (%s) · %s", "Steam did not download it (%s); check Steam", "Installed at %s, but the scan found no working copy", "Game running: %s. Close it before repairing links.", "Install SteamCMD in Settings · Workshop pages: %s", "SteamCMD download folder overlaps src:%s (%s)", app.CrowFolderOverlap, "data directory %s overlaps %s; RimArcho never writes into game or mod folders", "%s is not directly inside a subscription source", "SteamCMD item %s has no About/About.xml at %s", "New link path is occupied or inaccessible: %s", "%s: updating %s requires --from <zip|folder>", "%s: update check unavailable offline for %s", "Incoming link changed since preview: %s", "%s (%s %q) is subscribed already at %s", "%s Workshop items could not be checked", "Can't check incoming links in %s: %w", "Scan found no subscription at %s", "Link recovery still pending: %s", "Target changed since preview: %s", "Page already subscribed: %s", "Link changed since preview: %s", "Steam request failed (code %s)", "Steam is limiting requests; RimArcho asks again after %s", "Affected game running: %s", "%s is not a subscription", "SteamCMD item %s: %s · %s", "Invalid repair entry: %s", "Not a Workshop URL: %s", "Invalid Workshop ID %q", "Can't reattach %s: %s", "Unknown mod copy: %s", "Subscription %s: %w", "Game running: %s", "check failed: %s", "Repository: %s", "Version: %s", "failed: %s", "Page: %s"} {
		interfaceFormats = append(interfaceFormats, interfaceFormatFor(key))
	}
}

// interfaceFormatFor matches a whole line written with the format key.
func interfaceFormatFor(key string) interfaceFormat {
	pattern := regexp.QuoteMeta(key)
	for _, verb := range []string{"%s", "%d", "%w"} {
		pattern = strings.ReplaceAll(pattern, verb, "(.+?)")
	}
	pattern = strings.ReplaceAll(pattern, "%q", `"([^"]*)"`)
	return interfaceFormat{key, regexp.MustCompile("^" + pattern + "$")}
}

// Text translates fixed diagnostics and joined reasons, retaining data such as
// names, paths, site agreements and HRESULTs verbatim.
func Text(s string) string {
	if Lang() == "en" {
		s = l10ndata.LegacyEnglish(s)
	}

	if v := T(s); v != s {
		return v
	}
	if v, ok := runningText(s); ok {
		return v
	}
	if v, ok := BusyText(s); ok {
		return v
	}
	for _, f := range interfaceFormats {
		if match := f.re.FindStringSubmatch(s); match != nil {
			if Lang() == "en" {
				// a count of 1 in its singular ("1 operation was not simulated")
				if _, ok := l10ndata.EnglishOneRules()[f.key]; ok {
					args := make([]any, len(match)-1)
					for i, v := range match[1:] {
						args[i] = v
					}
					return fmt.Sprintf(strings.NewReplacer("%d", "%s", "%w", "%s").Replace(l10ndata.EnglishOne(f.key, T(f.key), args)), args...)
				}
				return s
			}
			args := make([]any, len(match)-1)
			for i, v := range match[1:] {
				args[i] = v
				if t, ok := knownText(v); ok {
					args[i] = t // "1 Workshop item", a nested reason; never a Mod's name or a path
				}
			}
			format := strings.NewReplacer("%d", "%s", "%w", "%s").Replace(T(f.key))
			return fmt.Sprintf(format, args...)
		}
	}
	if v, ok := errorText(s); ok {
		return v
	}
	if v, ok := errorParts(s); ok {
		return v
	}
	for _, sep := range []string{"\n", "; ", "\uff1b"} {
		if strings.Contains(s, sep) {
			parts := strings.Split(s, sep)
			changed := false
			for i := range parts {
				original := parts[i]
				parts[i] = Text(parts[i])
				if i > 0 && sep != "\n" {
					parts[i] = midLine(original, parts[i])
				}
				changed = changed || parts[i] != original
			}
			if !changed {
				return s
			}
			if sep == "\n" {
				return strings.Join(parts, "\n")
			}
			return strings.Join(parts, T("; "))
		}
	}
	if i := strings.LastIndex(s, " 0x"); i >= 0 {
		return T(s[:i]) + s[i:]
	}
	return s
}

// knownText is s translated when the interface knows it as a whole: a string of its own, a
// count phrase, a registered format, or "; " parts that are all known. A Mod's name, a path
// or Steam's own words are not, and stay as written even when they contain an interface
// phrase ("Tweaks; setting saved").
func knownText(s string) (string, bool) {
	if s == "" {
		return s, false
	}
	if countPhraseRe.MatchString(s) {
		return Text(s), true
	}
	if v := T(s); v != s {
		return v, true
	}
	if v, ok := runningText(s); ok {
		return v, true
	}
	for _, f := range interfaceFormats {
		if f.re.MatchString(s) {
			return Text(s), true
		}
	}
	if v, ok := errorText(s); ok {
		return v, true
	}
	if !strings.Contains(s, "; ") {
		return s, false
	}
	parts := strings.Split(s, "; ")
	for i, part := range parts {
		t, ok := knownText(part)
		if !ok {
			return s, false
		}
		if i > 0 {
			t = midLine(part, t)
		}
		parts[i] = t
	}
	return strings.Join(parts, T("; ")), true
}

// countPhraseRe is an argument that is itself a count phrase ("14 Workshop items"), the only
// kind Text translates inside another string: a Mod's name stays as its author wrote it.
var countPhraseRe = regexp.MustCompile(`^\d[\d,]* [^\\/]+$`)

// cliWords are the CLI's words for what the window calls otherwise (16 §7.2), said before a
// CLI line is matched against the window's strings.
var cliWords = strings.NewReplacer("the current plan", "the current list", "the lock library", "the backup library")

// Lines is Text for each line (a link plan's lines, a CLI note list).
func Lines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = Text(l)
	}
	return out
}

// cliKVRe is a `label: value` line of the CLI's output (render KV), and cliCountRe its
// subscription head ("workshop: 1 subscriptions").
var (
	cliKVRe    = regexp.MustCompile(`^(folder|result|note|version|warning|affected link|state|from|to|how|marker|plans|plan|steam): (.*)$`)
	cliCountRe = regexp.MustCompile(`^(workshop|git|page|update|remove|check): (\d+) subscriptions?$`)
)

// CLILine is one line of CLI output for a page that shows it (a dry-run preview): a line
// with its own translation as it is, else its parts translated, so the page reads in the
// interface language (VM round 2026-11-05: Add subscription's preview was English in the
// Chinese interface).
func CLILine(st *app.LoadoutState, s string) string {
	s = strings.TrimSpace(s)
	// "#ref Name dry run, nothing changed: would …" too (library move-to-locked). The window
	// shows these lines before the player confirms, so it says what will happen in its own
	// words: no "dry run, nothing changed" (CLI jargon, and noise before a confirm: Linux VM
	// 2026-12-14), and English "would …" reads "will …"; the CLI keeps its line.
	if i := strings.Index(s, "dry run, nothing changed: "); i >= 0 {
		out := CLILine(st, cliWords.Replace(s[i+len("dry run, nothing changed: "):]))
		head := strings.TrimSpace(s[:i])
		if rest, ok := strings.CutPrefix(out, "would "); ok {
			out = "Will " + rest
			if head != "" {
				out = "will " + rest
			}
		}
		if head != "" {
			return Humanize(st, head) + " " + out
		}
		return out
	}
	if m := cliCountRe.FindStringSubmatch(s); m != nil {
		return T(m[1]) + T(": ") + Tf("%s subscriptions", m[2])
	}
	if m := cliKVRe.FindStringSubmatch(s); m != nil {
		label := map[string]string{"plans": "lists", "plan": "list", "from": "source folder"}[m[1]] // "from" alone reads as the source of an operation in Japanese
		if label == "" {
			label = m[1]
		}
		return T(label) + T(": ") + Humanize(st, cliWords.Replace(m[2]))
	}
	return Humanize(st, s)
}

// midLine is translated text that continues a line after "; " (GitHub #78): Fragment, unless
// it is untranslated or keeps the original's capitalised first word (a Mod's name carried
// into the translation, "Gone Mod is no longer on disk").
func midLine(original, translated string) string {
	if translated == original {
		return translated
	}
	first := original
	if i := strings.IndexByte(first, ' '); i >= 0 {
		first = first[:i]
	}
	if r, _ := utf8.DecodeRuneInString(first); unicode.IsUpper(r) && strings.HasPrefix(translated, first) {
		return translated
	}
	return Fragment(translated)
}

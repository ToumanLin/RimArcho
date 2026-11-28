package app

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// Names for the values a settings file stores when no settings window was recorded (16 §2.9
// "Values"): a Mod usually translates its settings' labels in Languages/<language>/Keyed, and
// many name those entries after the value. A stored key gets a label only when exactly one
// entry is named after it; everything else keeps its key.

// SettingLabel is a stored value's name in the game's language.
type SettingLabel struct {
	Label string
	Tip   string // its description entry, "" none
}

const (
	keyedFileMax  = 2 << 20 // bytes read of one Keyed file
	keyedFilesMax = 60      // Keyed files read of one Mod
	keyedKeyMin   = 4       // a shorter key matches too much
	keyedLabelMax = 120     // a longer text is not a label
)

// Labels names keys from sm's Keyed translations in the game's language (English when the
// Mod has none in it); a key without a confident name is left out.
func (sm *ModSettingsMod) Labels(keys []string) map[string]SettingLabel {
	if sm == nil || sm.dir == "" || len(keys) == 0 {
		return nil
	}
	if sm.keyed == nil {
		sm.keyed = readKeyed(sm.dir, sm.gameMM, gameLanguage(sm.userData))
	}
	out := map[string]SettingLabel{}
	for _, k := range keys {
		if l, ok := keyedLabel(sm.keyed, k); ok {
			out[k] = l
		}
	}
	return out
}

// gameLanguage is the language folder the game runs in (Prefs.xml), "English" when unknown.
func gameLanguage(userData string) string {
	b, err := os.ReadFile(filepath.Join(userData, "Config", "Prefs.xml"))
	if err != nil || len(b) > 1<<20 {
		return "English"
	}
	if m := regexp.MustCompile(`<langFolderName>([^<]+)</langFolderName>`).FindSubmatch(b); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return "English"
}

// readKeyed reads a Mod's Keyed entries: its root, Common and the game version's folder,
// English first and the game's language over it.
func readKeyed(dir, mm, lang string) map[string]string {
	out := map[string]string{}
	files := 0
	short, _, _ := strings.Cut(lang, " (") // a folder named "ChineseSimplified (<its own name>)" is also "ChineseSimplified"
	for _, l := range []string{"English", short, lang} {
		for _, base := range []string{dir, filepath.Join(dir, "Common"), filepath.Join(dir, mm)} {
			if mm == "" && base != dir && filepath.Base(base) != "Common" {
				continue
			}
			keyed := filepath.Join(base, "Languages", l, "Keyed")
			ents, err := os.ReadDir(keyed)
			if err != nil {
				continue
			}
			for _, e := range ents {
				if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".xml") || files >= keyedFilesMax {
					continue
				}
				files++
				readKeyedFile(filepath.Join(keyed, e.Name()), out)
			}
		}
	}
	return out
}

func readKeyedFile(path string, out map[string]string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	d := xml.NewDecoder(io.LimitReader(f, keyedFileMax))
	d.Strict = false
	depth := 0
	var key string
	var text strings.Builder
	for {
		tok, err := d.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 2 {
				key = t.Name.Local
				text.Reset()
			}
		case xml.CharData:
			if depth >= 2 { // text inside rich-text tags too
				text.Write(t)
			}
		case xml.EndElement:
			if depth == 2 && key != "" {
				out[key] = strings.TrimSpace(text.String())
			}
			depth--
		}
	}
}

var keyedSuffixes = []string{"", "label", "title", "name"}
var keyedTipSuffixes = []string{"desc", "description", "tooltip", "tip", "help"}

func keyedNorm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// keyedLabel is the one entry named after key: its name is the key, or ends with it after a
// separator (a Mod's prefix), with or without "label", "title" or "name" after it.
func keyedLabel(keyed map[string]string, key string) (SettingLabel, bool) {
	want := keyedNorm(key)
	if len(want) < keyedKeyMin {
		return SettingLabel{}, false
	}
	named := func(entry, suffix string) bool {
		n := keyedNorm(entry)
		if !strings.HasSuffix(n, want+suffix) {
			return false
		}
		if len(n) == len(want)+len(suffix) {
			return true
		}
		// a prefix must end at a separator in the entry's own spelling
		rest := entry
		for cut := len(n) - len(want) - len(suffix); cut > 0 && rest != ""; rest = rest[1:] {
			if keyedNorm(rest[:1]) != "" {
				cut--
			}
		}
		return strings.HasPrefix(rest, "_") || strings.HasPrefix(rest, ".")
	}
	var hit, hitKey string
	n := 0
	for _, suffix := range keyedSuffixes {
		for entry, text := range keyed {
			if named(entry, suffix) && text != "" && len(text) <= keyedLabelMax && !strings.Contains(text, "\n") {
				hit, hitKey = text, entry
				n++
			}
		}
		if n > 0 {
			break // the plainest spelling wins; several of it are no answer
		}
	}
	if n != 1 {
		return SettingLabel{}, false
	}
	l := SettingLabel{Label: stripTags(hit)}
	base := keyedNorm(hitKey)
	for _, s := range keyedSuffixes[1:] {
		base = strings.TrimSuffix(base, s)
	}
	for entry, text := range keyed {
		en := keyedNorm(entry)
		for _, s := range keyedTipSuffixes {
			if en == base+s && text != "" {
				l.Tip = stripTags(text)
			}
		}
	}
	return l, l.Label != ""
}

var keyedTags = regexp.MustCompile(`<[^>]*>`)

func stripTags(s string) string {
	s = strings.ReplaceAll(s, `\n`, "\n")
	return strings.TrimSpace(keyedTags.ReplaceAllString(s, ""))
}

// keyedSource fills what Labels reads from: the Mod's folder, the game's version, and the
// user data folder whose Prefs.xml names the game's language. Nothing is read until Labels.
func (sm *ModSettingsMod) keyedSource(dir, gameVersion, userData string) {
	sm.dir, sm.gameMM, sm.userData = dir, env.MajorMinor(gameVersion), userData
}

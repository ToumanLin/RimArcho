package view

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

// Package view holds the shared interface models and text (16 §1).
// Interface keys are English; CLI output stays English (13 §1.1).
var selectedLocale atomic.Pointer[localeTable]

// Lang returns the selected locale directory name, or en for English.
func Lang() string {
	if table := selectedLocale.Load(); table != nil {
		return table.Name
	}
	return "en"
}

// Table returns the selected language's interface text. Callers must not modify it.
func Table() map[string]string {
	if table := selectedLocale.Load(); table != nil {
		return table.Text
	}
	return enText
}

// SetLang selects a locale, with ARCHO_LANG overriding the setting and auto using the OS.
// Each locale is parsed once, only when selected. English never parses Chinese resources.
func SetLang(v string) {
	if load, ok := locales[l10ndata.ResolveLang(v)]; ok {
		selectedLocale.Store(load())
		return
	}
	selectedLocale.Store(nil)
}

// T translates an interface string, falling back to its English source.
func T(s string) string {
	out := t(s)
	if said.on.Load() {
		noteSaid(out, s, nil)
	}
	return out
}

func t(s string) string {
	if table := selectedLocale.Load(); table != nil {
		if text, ok := table.Text[s]; ok {
			return text
		}
		if text, ok := table.ExtraText[s]; ok {
			return text
		}
		return s
	}
	if text, ok := enText[s]; ok {
		return text
	}
	return s
}

// enText is English the interface says differently from the text it is given: app and
// modchanges write these in the CLI's words (plan, build), which the CLI keeps for agents;
// the interface uses the player's (16 §7.2).
var enText = map[string]string{
	"stored data kept":                              "Data update failed. Kept existing data.",
	"your locked version stays behind":              "your backup version stays behind",
	"your locked version stays behind (%d updates)": "your backup version stays behind (%d updates)",
	"enter an environment name":                     "Enter a game config name",
	"environment name":                              "Game config name",
	"game installation":                             "game folder",
	"add environment":                               "Add Game Config",
	"environment":                                   "Game Config",
	"environments":                                  "Game configs",
	"game folder":                                   "game folder",
	"RimArcho's link for this plan":                 "RimArcho's link for this list",
	"a plan needs a name":                           "a list needs a name",
	"gone; the plan uses it":                        "gone; the list uses it",
	"in no plan":                                    "in no list",
	"the current plan":                              "the current list",
	"the current plan since the last scan":          "the current list since the last scan",
	"the current plan since you last played":        "the current list since you last played",
	"an unfinished build":                           "an unfinished pack",
	"the build was stopped":                         "stopped; what it copied is deleted",
	"download the new RimArcho AppImage from the release page and replace this AppImage file with it": "replace this AppImage with the one on the release page.",
	// labels whose capitalised key means something else in other languages (#78): "About"
	// is About.xml, "Notes" the severity group, "Patches" the game's Patches folder
	"about":   "About",
	"notes":   "Notes",
	"patches": "Patches",
}

// Tf translates a format string, then formats; English counts of 1 take their singular
// (l10ndata.EnglishOne).
func Tf(f string, a ...any) string {
	var out string
	if selectedLocale.Load() == nil {
		out = fmt.Sprintf(l10ndata.EnglishOne(f, t(f), a), a...)
	} else {
		out = fmt.Sprintf(t(f), a...)
	}
	if said.on.Load() && l10ndata.Replayable(f) {
		noteSaid(out, f, a)
	}
	return out
}

// said holds, while Can it run builds its items (sayingWordings), the texts T and Tf made
// and the English key and arguments each was made from: a hidden item keeps them, so it is
// said again in the current language (16 §2.14). Other times T and Tf note nothing.
var said struct {
	on atomic.Bool
	mu sync.Mutex
	n  int // builds under way
	m  map[string]l10ndata.Wording
}

// sayingWordings starts noting texts; the func it returns stops (the last one forgets them).
func sayingWordings() func() {
	said.mu.Lock()
	if said.n++; said.n == 1 {
		said.m = map[string]l10ndata.Wording{}
		said.on.Store(true)
	}
	said.mu.Unlock()
	return func() {
		said.mu.Lock()
		if said.n--; said.n == 0 {
			said.m = nil
			said.on.Store(false)
		}
		said.mu.Unlock()
	}
}

// noteSaid notes that text was made from key with args. An argument that was itself a
// whole interface text is kept as its key (Wording.Keys), to be said again in turn.
func noteSaid(text, key string, args []any) {
	if text == "" {
		return
	}
	w := l10ndata.Wording{Format: key}
	said.mu.Lock()
	defer said.mu.Unlock()
	if said.m == nil {
		return
	}
	if len(args) > 0 {
		w.Args = make([]string, len(args))
		for i, v := range args {
			w.Args[i] = fmt.Sprint(v)
			if s, ok := v.(string); ok {
				if inner, ok := said.m[s]; ok && len(inner.Args) == 0 {
					w.Args[i], w.Keys = inner.Format, append(w.Keys, i)
				}
			}
		}
	}
	said.m[text] = w
}

// saidAs is the wording text was noted with while Can it run builds its items.
func saidAs(text string) (l10ndata.Wording, bool) {
	said.mu.Lock()
	defer said.mu.Unlock()
	w, ok := said.m[text]
	return w, ok
}

// ExtraText holds translations for English keys replacing older mixed-language keys.
// Table retains every original key so existing callers and translation audits stay stable.
func ExtraText() map[string]string {
	table := selectedLocale.Load()
	if table == nil {
		return map[string]string{"@one": l10ndata.EnglishOneJSON()} // the window's Tf (api.js)
	}
	extra := map[string]string{}
	for key, value := range table.ExtraText {
		if !strings.HasPrefix(key, "@") {
			extra[key] = value
		}
	}
	return extra
}

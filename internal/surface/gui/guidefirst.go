//go:build windows || cgo

package gui

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The first run's choices (16 §2.15): the language on "found", and the switches on
// "Read the mods".

// GuideLanguage is the language row: the setting's value, its choices and their labels,
// and the name of the language "Follow system" means here.
type GuideLanguage struct {
	Value  string   `json:"value"`
	Codes  []string `json:"codes"`
	Labels []string `json:"labels"`
	System string   `json:"system"`
}

// GuideLanguages reads the language row's choices: English, Simplified and Traditional
// Chinese, then the others by code, each named in itself.
func (s *API) GuideLanguages() GuideLanguage {
	s.mu.Lock()
	v := cmds.Setting(s.a, "ui.lang")
	s.mu.Unlock()
	out := GuideLanguage{Value: v, System: languageName(l10ndata.ResolveLang("auto"))}
	if out.Value == "" {
		out.Value = "auto"
	}
	codes := []string{"en", "zh", l10ndata.TraditionalChinese}
	for _, c := range l10ndata.LanguageCodes() {
		if c != "auto" && !slices.Contains(codes, c) {
			codes = append(codes, c)
		}
	}
	for _, c := range codes {
		out.Codes = append(out.Codes, c)
		out.Labels = append(out.Labels, languageName(c))
	}
	return out
}

// languageName is a bundled language's own name; English has no locale folder.
func languageName(code string) string {
	if code == "en" {
		return "English"
	}
	return l10ndata.LanguageName(code)
}

// GuideChoices are step 2's switches (16 §2.15). Showing a draft does not apply
// the shared fallback/usage choice or the separate Mod facts choice.
type GuideChoices struct {
	Updates      bool   `json:"updates"`
	Monitor      bool   `json:"monitor"`
	UsagePreview string `json:"usagePreview"`
	Fallback     bool   `json:"fallback"`
	Beta         bool   `json:"beta"`
	Research     bool   `json:"research"`
	ResearchNote string `json:"researchNote"` // its gain (RSC, where it works) and its terms
	ModFacts     bool   `json:"modFacts"`
	// TagRows is ui.tagrows (band, background, title): it applies at once (issue #66)
	TagRows string `json:"tagRows"`
	// how the rows look besides the tag colour (16 §2.5): ui.thumbs, ui.rowpos, ui.rowicons
	Thumbs   bool `json:"thumbs"`
	RowPos   bool `json:"rowPos"`
	RowIcons bool `json:"rowIcons"`
	// ModText is modtext.show (07 §6.1): suggested names and summaries, off by default; the
	// switch writes at once, like Updates and Monitor
	ModText bool `json:"modText"`
	// Archo is ui.archo.motion (16 §2.15, §7.1): live, still or off (no Archo, and the window's
	// icon without her); it writes at once and the page follows (reaccent)
	Archo string `json:"archo"`
}

func (s *API) GuideChoices() GuideChoices {
	s.mu.Lock()
	defer s.mu.Unlock()
	fallback := cmds.Setting(s.a, "network.fallback")
	return GuideChoices{Updates: s.a.AutomaticEnabled(), Monitor: s.a.MonitorDefault(),
		UsagePreview: view.UsagePingPreview(s.a),
		Fallback:     fallback == "on" || fallback == "legacy" && cmds.Setting(s.a, "usage.ping") != "off",
		ModFacts:     s.a.FactsChosen(), Research: s.a.ResearchChosen(), Beta: s.a.NetworkBetaChosen(), ResearchNote: view.ResearchIntro(s.a) + "\n" + view.ResearchTerms(), TagRows: cmds.Setting(s.a, "ui.tagrows"),
		Thumbs: cmds.Setting(s.a, "ui.thumbs") == "on", RowPos: cmds.Setting(s.a, "ui.rowpos") == "on", RowIcons: cmds.Setting(s.a, "ui.rowicons") != "off",
		ModText: cmds.Setting(s.a, "modtext.show") == "on", Archo: cmds.Setting(s.a, "ui.archo.motion")}
}

// GuideHold keeps the automatic checks (16 §2.16.1 A01) from starting while the first run
// has not passed "Read the mods", so its "check for updates: off" takes effect before the
// first download. It lasts only while the window runs.
func (s *API) GuideHold() { s.guideHold.Store(true) }

// GuideChoicesDone is step 2's "next" (or the guide's end): the automatic checks may start.
// With Archo Monitor off, the scan of the games just added (envs) may still have put it in
// their lists; it comes out again as one undoable edit per list.
//
// Only confirmation supplies the network and Mod facts choices (16 §2.15).
func (s *API) GuideChoicesDone(envs []string, fallback, modFacts, research, beta string) error {
	confirmed := fallback != "" || modFacts != "" || research != "" || beta != ""
	if confirmed && ((fallback != "on" && fallback != "off") || (modFacts != "on" && modFacts != "off") || (research != "on" && research != "off")) {
		return fmt.Errorf("guide choices must each be on or off")
	}
	if confirmed && (beta != "off" && beta != "on" || beta == "on" && research != "on") {
		return fmt.Errorf("%s", view.T("Turn on Improve network stability first."))
	}
	if err := s.finishGuideScans(envs); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.guideHold.Load() {
		if confirmed {
			if err := cmds.SetGuideNetworkChoices(s.a, fallback, modFacts, research, beta); err != nil {
				return err
			}
		}
		s.guideHold.Store(false)
		s.scheduleRSCLocked()
		if confirmed && beta == "on" {
			s.scheduleBetaLocked()
		}
	}
	return nil
}

// OptInRow is one row of the "not decided yet" popup: a switch only the player turns on,
// in the interface language, with the guide's icon and one-line meaning.
type OptInRow struct {
	Key   string `json:"key"`
	Icon  string `json:"icon"`
	Label string `json:"label"`
	Note  string `json:"note"`
}

// optInRow: Improve network stability says first that it turns on RSC, where it does.
func (s *API) optInRow(o cmds.OptIn) OptInRow {
	note := view.T(o.Note)
	if o.Key == "network.research" {
		note = view.ResearchNote(s.a)
	}
	return OptInRow{Key: o.Key, Icon: o.Icon, Label: view.T(o.Label), Note: note}
}

// OptInsAsk is the popup's question (16 §2.15): the opt-ins this player has not decided
// yet, once per window start, never with no Game Config (the first-run guide asks them
// there) and not again on the day of a "later". Each later call this start returns none.
func (s *API) OptInsAsk() []OptInRow {
	// Only the synthetic host suppresses the automatic question. DevTools,
	// profiling and a custom home are also used in ordinary player windows.
	// Do not record a decision or "later": the manual dialog stays available.
	if os.Getenv("RIMARCHO_MEMPROBE") == "host" {
		return nil
	}
	if s.optInsAsked.Swap(true) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if es, err := s.a.Store.Envs(); err != nil || len(es) == 0 {
		return nil
	}
	var out []OptInRow
	for _, o := range cmds.OptInsDue(s.a) {
		out = append(out, s.optInRow(o))
	}
	return out
}

// OptInsUndecided is every opt-in not chosen yet, for the start page's line (16 §2.15):
// unlike OptInsAsk it answers on every call and also on the day of a "later".
func (s *API) OptInsUndecided() []OptInRow {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []OptInRow
	for _, o := range cmds.UndecidedOptIns(s.a) {
		out = append(out, s.optInRow(o))
	}
	return out
}

// undecidedLabelsLocked are the labels of the opt-ins not chosen yet, for the start page.
func (s *API) undecidedLabelsLocked() []string {
	var out []string
	for _, o := range cmds.UndecidedOptIns(s.a) {
		out = append(out, view.T(o.Label))
	}
	return out
}

// OptInsSave is the popup's "save": every key shown counts as decided, on only when in on.
func (s *API) OptInsSave(shown, on []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := cmds.SaveOptIns(s.a, shown, on); err != nil {
		return err
	}
	if slices.Contains(shown, "network.research") {
		s.scheduleRSCLocked()
	}
	return nil
}

// OptInsLater is the popup's "later" (or esc): asked again on a start after today.
func (s *API) OptInsLater() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cmds.OptInsLater(s.a)
}

func (s *API) finishGuideScans(envs []string) error {
	if len(envs) == 0 {
		return nil
	}
	r, err := s.detachedReader()
	if err != nil {
		return err
	}
	defer r.Close()
	if r.MonitorDefault() {
		return nil
	}
	removed := false
	for _, n := range envs {
		r.EnvName = n
		was, err := r.DropMonitor()
		if err != nil {
			return err
		}
		removed = removed || was
	}
	if removed {
		s.mu.Lock()
		s.board, s.needs = nil, nil
		s.mu.Unlock()
	}
	return nil
}

// GuideSecond is what the guide's last step shows (16 §2.15): what is in use and the names
// proposed for a second Mod list and a second Game Config.
func (s *API) GuideSecond() (*view.GuideSecond, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return view.SecondOf(r)
}

// GuideSecondList copies the list in use under name; the list in use stays (16 §2.15).
func (s *API) GuideSecondList(name string) error {
	release, err := s.lockEdit()
	if err != nil {
		return err
	}
	defer release()
	s.board, s.needs = nil, nil
	return view.AddSecondList(s.a, name)
}

// GuideSecondConfig adds a Game Config beside the one in use, which stays in use: the same
// game folder and list, its own Mod options, game settings and saves (16 §2.15).
func (s *API) GuideSecondConfig(name string) error {
	r, err := s.detachedReader()
	if err != nil {
		return err
	}
	defer r.Close()
	if err := view.AddSecondConfig(r, name); err != nil {
		return errors.New(view.Humanize(nil, err.Error()))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.board, s.needs = nil, nil
	return nil
}

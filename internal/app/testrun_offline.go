package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// An offline run (1.7, 20 §2) never reaches Steam: the game's Mods folder is the run's own
// folder of links, one to every plan Mod outside Data/ (Workshop Mods included), and the test
// hook skips Steam's start. Nothing in the game folder changes: Mods/ is neither read nor
// written, so no link is made there and nothing is moved aside.

// offlineModsDir is the run's Mods folder under the Game Config's test folder.
const offlineModsDir = "mods"

// harmonyDLL is where the Harmony Mod (harmonyPkg) keeps the 1.7 0Harmony.dll the hook patches the game with.
var harmonyDLL = filepath.Join("1.7", "Assemblies", "0Harmony.dll")

// harmonyHelperLink names the link to an installed Harmony a plan without Harmony gets: in the
// run's Mods folder but not in its list, so the game does not load it as a Mod.
const harmonyHelperLink = DeployPrefix + "harmony_helper"

// offlineSetup is an offline run's Mods folder, its links and the Harmony inside it.
type offlineSetup struct {
	mods, harmony string
	add           []LinkChange
}

// planOffline lists the links of an offline run: every plan Mod outside Data/ the game can
// load, the probe, and Harmony. It refuses when no 1.7 Harmony is installed: without it the
// game cannot be kept offline, and the run must not go online instead (20 §2).
func (a *App) planOffline(st *LoadoutState, base string, probe *probeSetup) (*offlineSetup, map[string]string, error) {
	s := &offlineSetup{mods: filepath.Join(base, offlineModsDir)}
	blocked := map[string]string{}
	taken := map[string]bool{}
	harmonyLink := ""
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		if m == nil || m.Kind == source.Official {
			continue
		}
		real, err := source.RealPath(st.Ix.ModDir(m))
		if err != nil {
			blocked[m.ID] = "its folder cannot be read: " + err.Error()
			continue
		}
		name := DeployName(m)
		if taken[strings.ToLower(name)] {
			blocked[m.ID] = "another Mod of the list has the link name " + name
			continue
		}
		taken[strings.ToLower(name)] = true
		s.add = append(s.add, LinkChange{Op: "add", Name: name, Target: real, Mod: m.ID})
		if strings.EqualFold(m.PackageID, harmonyPkg) && fileExists(filepath.Join(real, harmonyDLL)) {
			harmonyLink = name
		}
	}
	if probe != nil {
		name := probeLinkPrefix + probeLinkChars.ReplaceAllString(probe.report.PackageID, "_")
		real, err := source.RealPath(probe.report.Folder)
		if err != nil {
			return nil, nil, err
		}
		s.add = append(s.add, LinkChange{Op: "add", Name: name, Target: real})
	}
	if harmonyLink == "" {
		for _, m := range st.Ix.Mods {
			if !strings.EqualFold(m.PackageID, harmonyPkg) || m.Status != identity.Live {
				continue
			}
			if real, err := source.RealPath(st.Ix.ModDir(m)); err == nil && fileExists(filepath.Join(real, harmonyDLL)) {
				harmonyLink = harmonyHelperLink
				s.add = append(s.add, LinkChange{Op: "add", Name: harmonyLink, Target: real})
				break
			}
		}
	}
	if harmonyLink == "" {
		return nil, nil, fmt.Errorf("test run: a 1.7 test run keeps the game offline with the Harmony Mod (%s), and no installed copy has %s; install Harmony, or give --online to run with Steam as before", harmonyPkg, filepath.ToSlash(harmonyDLL))
	}
	s.harmony = filepath.Join(s.mods, harmonyLink, harmonyDLL)
	return s, blocked, nil
}

// startOffline empties the run's Mods folder of anything but RimArcho's links, then links.
// The returned func removes the links again.
func (a *App) startOffline(base string, s *offlineSetup) (func() error, error) {
	if entries, err := os.ReadDir(s.mods); err == nil {
		for _, de := range entries {
			path := filepath.Join(s.mods, de.Name())
			if !managedLink(de.Name()) || !source.IsLink(path) {
				return nil, fmt.Errorf("test run: %s holds %s, which RimArcho did not link; move it away", s.mods, de.Name())
			}
			if err := a.applyLinks(s.mods, []LinkChange{{Op: "remove", Name: de.Name()}}); err != nil {
				return nil, err
			}
		}
	}
	if err := os.MkdirAll(s.mods, 0o755); err != nil {
		return nil, err
	}
	undo, _, blocked, err := a.addTestLinks(base, s.mods, s.add, nil)
	if err != nil {
		return nil, err
	}
	if len(blocked) > 0 {
		return nil, errors.Join(fmt.Errorf("test run: some links of the offline run could not be made"), undo())
	}
	return undo, nil
}

// offlineTokens are the list's identifiers as an offline game sees them: every Mod is in its
// Mods folder, so none is a Workshop copy beside a local one ("<packageId>_steam").
func offlineTokens(st *LoadoutState, tokens []string) []string {
	listed := map[string]bool{}
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil {
			listed[strings.ToLower(m.PackageID)] = true
		}
	}
	out := make([]string, len(tokens))
	for i, t := range tokens {
		if base, ok := strings.CutSuffix(strings.ToLower(t), "_steam"); ok && listed[base] {
			t = base
		}
		out[i] = t
	}
	return out
}

// hiddenRun: a 1.7 run on Windows starts on a hidden desktop unless it was asked to be
// visible. 1.6 runs stay visible: a hidden 1.6 game has not been tried (20 §2).
func hiddenRun(o TestRunOptions, waylith bool, goos string) bool {
	return !o.Visible && waylith && goos == "windows"
}

// TestRunEvidence is what a run shows beyond its errors (20 §2): whether it stayed offline and
// hidden, the steps it reached and the first that failed, its screenshots and a short summary
// of its log.
type TestRunEvidence struct {
	Offline *gametest.OfflineEvidence `json:"offline,omitempty"`
	// OfflineNote: why the run was not offline (1.6 has no .NET startup hooks; --online).
	OfflineNote string `json:"offline_note,omitempty"`
	// Window: hidden (its own desktop) or visible; WindowNote says why a run was visible.
	Window     string        `json:"window"`
	WindowNote string        `json:"window_note,omitempty"`
	Steps      []TestRunStep `json:"steps"`
	FailedStep string        `json:"failed_step,omitempty"`
	Screens    []string      `json:"screenshots,omitempty"`
	// ScreenshotNote: why the run has no screenshot, when it skipped it (displays off).
	ScreenshotNote string            `json:"screenshot_note,omitempty"`
	Log            *TestRunLogDigest `json:"log,omitempty"`
}

// TestRunStep is one stage of a run and whether it passed.
type TestRunStep struct {
	Step   string `json:"step"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// TestRunLogDigest: the first error cluster in the log and the most frequent ones, with the Mods
// they are attributed to, cut short (the full list is clusters).
type TestRunLogDigest struct {
	Lines    int              `json:"lines,omitempty"`
	Errors   int              `json:"errors"`
	First    *TestRunCluster  `json:"first,omitempty"`
	Frequent []TestRunCluster `json:"frequent,omitempty"`
}

// TestRunSelfCheck is a map run's cost-list and recipe self-checks: only the issues a run with
// no Mods does not have (20 §2).
type TestRunSelfCheck struct {
	New []TestRunSelfIssue `json:"new"`
	// NewTotal: all new issues, New lists up to testRunListLimit.
	NewTotal int `json:"new_total"`
	// Baseline: the issues the game has without Mods, which are left out.
	Baseline int    `json:"baseline"`
	Error    string `json:"error,omitempty"`
}

type TestRunSelfIssue struct {
	Def   string `json:"def"` // ThingDef ArchoWidget
	Field string `json:"field"`
	Issue string `json:"issue"`
	// Mod: the Mod that defines the def; for an official def a Mod's patch changed, "".
	Mod string `json:"mod,omitempty"`
}

// digestLimit cuts a digest's messages; MCP readers get the full ones in clusters.
const digestLimit = 160

func digestCluster(c TestRunCluster) TestRunCluster {
	return TestRunCluster{Class: c.Class, Message: cutRunes(c.Message, digestLimit), Count: c.Count, Mods: c.Mods, Confidence: c.Confidence}
}

// testRunEvidence fills the report's evidence once the log has been attributed.
func testRunEvidence(r *TestRunReport, raw *gametest.Result, c *testRunSetup) {
	ev := r.Evidence
	ev.Offline, ev.Screens, ev.ScreenshotNote = raw.Offline, raw.Screenshots, raw.ShotSkipped
	if raw.Desktop != "" {
		ev.Window = "hidden"
	}
	add := func(step string, ok bool, detail string) {
		ev.Steps = append(ev.Steps, TestRunStep{Step: step, OK: ok, Detail: detail})
		if !ok && ev.FailedStep == "" {
			ev.FailedStep = step
		}
	}
	add("start", raw.Status != "start-failed", "")
	if off := raw.Offline; off != nil {
		detail := "Steam not initialized; SteamManager.InitIfNeeded skipped"
		ok := off.Hook == "patched" && off.SteamLibrary == "" && (off.SteamInitialized == nil || !*off.SteamInitialized)
		switch {
		case off.Hook == "failed":
			detail = "the test hook stopped the game: " + off.Error
		case off.Hook != "patched":
			detail = "the test hook did not report before the game started; the run was stopped"
		case off.SteamLibrary != "":
			detail = "the game loaded " + off.SteamLibrary + "; the run was stopped at once"
		case off.SteamInitialized != nil && *off.SteamInitialized:
			detail = "Steam was initialized"
		case !off.SteamSkipped:
			detail = "Steam not initialized; the game had not tried to start it yet"
		}
		if n := off.SteamRefused; ok && n != nil {
			detail += fmt.Sprintf("; Steam's library refused %d time(s) to %s", n.Count, strings.Join(r.steamRefused(), ", "))
		}
		add("offline", ok, detail)
	}
	if raw.Status == "crashed" {
		detail := "the game crashed"
		if raw.CrashReport != "" {
			detail += "; its report: " + raw.CrashReport
		}
		add("no crash", false, detail)
	}
	if raw.Status == "start-failed" || raw.Status == "offline-failed" || raw.Status == "steam-touched" || raw.Status == "crashed" {
		ev.Log = logDigest(r)
		return
	}
	reached := map[string]int{"loading": 0, "menu": 1, "new": 2, "save": 2}[raw.Phase]
	add("load to menu", reached >= 1 || r.Status == "map" || r.Status == "save" || r.Status == "probe", "")
	// With ticks to play, a map or save that loaded and then ran out of time fails the play
	// step, not the load (Linux re-check 2026-12-10: "failed step: load save" after 10 minutes
	// of play on the loaded save).
	loaded := reached >= 2 && (r.Ticks > 0 || r.Status != "timeout" && r.Status != "exited")
	switch c.mode {
	case "map":
		add("map", loaded, "")
	case "save":
		add("load save", loaded, "")
	}
	if r.Ticks > 0 {
		add(playStep(r.Ticks), r.TicksReached > 0, "")
	}
	if c.probe != nil {
		add("probe", r.Probe != nil && r.Probe.Outcome == "result", "")
	}
	if sc := r.SelfCheck; sc != nil {
		detail := fmt.Sprintf("%d new issue(s), %d without Mods left out", sc.NewTotal, sc.Baseline)
		if sc.Error != "" {
			detail = sc.Error
		}
		add("self-check", sc.Error == "" && sc.NewTotal == 0, detail)
	}
	add("no errors", r.ClustersTotal == 0, fmt.Sprintf("%d error cluster(s)", r.ClustersTotal))
	ev.Log = logDigest(r)
}

// playStep names the play step; the lag analysis plays until Archo Monitor quits the game,
// so its tick count is no number a player asked for.
func playStep(ticks int) string {
	if ticks >= lagTicks {
		return "lag analysis"
	}
	return fmt.Sprintf("play %d ticks", ticks)
}

func logDigest(r *TestRunReport) *TestRunLogDigest {
	d := &TestRunLogDigest{Errors: r.ClustersTotal}
	if len(r.Clusters) == 0 {
		return d
	}
	first := digestCluster(r.Clusters[0])
	d.First = &first
	byCount := slices.Clone(r.Clusters)
	slices.SortStableFunc(byCount, func(x, y TestRunCluster) int { return y.Count - x.Count })
	for _, c := range byCount[:min(3, len(byCount))] {
		if c.Count > 1 {
			d.Frequent = append(d.Frequent, digestCluster(c))
		}
	}
	return d
}

// selfCheckBaselineFile caches the no-Mods self-check per game build (20 §2).
const selfCheckBaselineFile = "selfcheck-baseline.json"

type selfCheckBaseline struct {
	Game   string   `json:"game"`   // game version and official content
	Issues []string `json:"issues"` // SelfCheckIssue keys
}

// selfCheckBaseline returns the issue keys of a run with only the official content, running
// one (a menu run, offline and hidden like the plan's) when the cache is for another build.
func (a *App) selfCheckBaseline(ctx context.Context, st *LoadoutState, base string, off *offlineSetup, hidden bool) (map[string]bool, error) {
	e := st.Ix.Env
	var official []string
	for _, m := range st.Ix.Mods {
		if m.Kind == source.Official && m.Status == identity.Live {
			official = append(official, strings.ToLower(m.PackageID))
		}
	}
	slices.Sort(official)
	official = slices.Compact(official)
	game := e.GameVersion + " " + strings.Join(official, ",")
	path := filepath.Join(base, selfCheckBaselineFile)
	var cached selfCheckBaseline
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &cached) == nil && cached.Game == game {
		return keySet(cached.Issues), nil
	}
	data, runDir := filepath.Join(base, "baseline-data"), filepath.Join(base, "baseline-run")
	if err := os.MkdirAll(filepath.Join(data, "Config"), 0o755); err != nil {
		return nil, err
	}
	known := slices.DeleteFunc(slices.Clone(official), func(p string) bool { return p == "ludeon.rimworld" })
	cfg, err := loadout.Render(nil, e.GameVersion, official, known)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(data, "Config", "ModsConfig.xml"), cfg, 0o644); err != nil {
		return nil, err
	}
	a.keepDefaultLogs(e) // a 1.7 test run's exit stub would push out the player's Player.log
	defer a.restoreDefaultLogs(e)
	raw, err := gametest.Run(ctx, gametest.Options{
		GameRoot: e.GameRoot, GameVersion: e.GameVersion, DataDir: data, RunDir: runDir, Timeout: 10 * time.Minute,
		Offline: &gametest.Offline{Mods: off.mods, Harmony: off.harmony}, SelfCheck: true, Hidden: hidden,
		Start: a.TestGameStart, StartHidden: a.TestGameStartHidden, DisplaysOff: a.TestDisplaysOff,
	})
	if err != nil {
		return nil, fmt.Errorf("the run without Mods: %w", err)
	}
	if raw.SelfCheck == nil || raw.SelfCheck.Error != "" || raw.Status != "menu" {
		why := "status " + raw.Status
		if raw.SelfCheck != nil && raw.SelfCheck.Error != "" {
			why = raw.SelfCheck.Error
		}
		return nil, fmt.Errorf("the run without Mods gave no self-check (%s)", why)
	}
	cached = selfCheckBaseline{Game: game, Issues: []string{}}
	for _, i := range raw.SelfCheck.Issues {
		cached.Issues = append(cached.Issues, i.Key())
	}
	b, err := json.MarshalIndent(cached, "", "  ")
	if err == nil {
		err = os.WriteFile(path, append(b, '\n'), 0o644)
	}
	return keySet(cached.Issues), err
}

func keySet(keys []string) map[string]bool {
	out := map[string]bool{}
	for _, k := range keys {
		out[k] = true
	}
	return out
}

// newSelfIssues keeps the issues the baseline does not have, naming each def's Mod.
func newSelfIssues(st *LoadoutState, sc *gametest.SelfCheck, baseline map[string]bool, baseErr error) *TestRunSelfCheck {
	out := &TestRunSelfCheck{New: []TestRunSelfIssue{}, Baseline: len(baseline)}
	switch {
	case sc == nil:
		out.Error = "the game did not answer the self-check request"
		return out
	case sc.Error != "":
		out.Error = sc.Error
		return out
	case baseErr != nil:
		out.Error = "no baseline without Mods: " + baseErr.Error()
		return out
	}
	names := map[string]string{}
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil {
			names[strings.ToLower(m.PackageID)] = m.DisplayName()
		}
	}
	for _, i := range sc.Issues {
		if baseline[i.Key()] {
			continue
		}
		out.NewTotal++
		if len(out.New) >= testRunListLimit {
			continue
		}
		mod := ""
		if !i.Official {
			mod = names[strings.ToLower(i.PackageID)]
			if mod == "" {
				mod = i.PackageID
			}
		}
		out.New = append(out.New, TestRunSelfIssue{Def: i.DefType + " " + i.Def, Field: i.Field, Issue: i.Issue, Mod: mod})
	}
	if sc.Truncated {
		// The hook stops listing after 200: the rest cannot be compared, so count them as new.
		out.NewTotal = max(out.NewTotal, sc.Total-len(baseline))
	}
	return out
}

// waylithGame reports whether a Game Config's game is 1.7 (Waylith, a .NET program).
func waylithGame(e *env.Environment) bool {
	return gametest.Waylith(e.GameRoot, e.GameVersion)
}

// testRunGOOS is the system the run is on (the detected one in tests).
func (a *App) testRunGOOS() string {
	if a.Detect.GOOS != "" {
		return a.Detect.GOOS
	}
	return runtime.GOOS
}

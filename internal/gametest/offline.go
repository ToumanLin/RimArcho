package gametest

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// testHook is the .NET startup hook of 1.7 test runs (testhook/): it keeps the game offline and
// answers requests for a screenshot and the self-checks (20 §2).
//
//go:embed testhook/ArchoTestRun.dll
var testHook []byte

const testHookName = "ArchoTestRun.dll"

// Offline is how a 1.7 run reaches its Mods without Steam (20 §2).
type Offline struct {
	// Mods: the run's own Mods folder (links to every plan Mod outside Data/), which the hook
	// makes the game's. Harmony: the 1.7 0Harmony.dll inside it the hook patches with.
	Mods, Harmony string
}

// OfflineEvidence is what an offline run shows about Steam (20 §2).
type OfflineEvidence struct {
	// Hook: patched (checked the game and patched it before Main), failed (refused this game
	// build: Error says why; the game exited before it started) or missing (never reported).
	Hook  string `json:"hook"`
	Error string `json:"error,omitempty"`
	// SteamSkipped: the game called SteamManager.InitIfNeeded and the hook skipped it.
	SteamSkipped bool `json:"steam_init_skipped"`
	// SteamInitialized: SteamManager.Initialized when the hook last answered; nil when it did not.
	SteamInitialized *bool `json:"steam_initialized,omitempty"`
	// SteamLibrary: a Steam library (steam_api64.dll, steamclient64.dll) was seen loaded in the
	// game process; the run was then stopped at once.
	SteamLibrary string `json:"steam_library,omitempty"`
	// SteamRefused: the loads of a Steam library the hook refused, so that a Mod's call to Steam
	// threw instead of ending the run; nil when no Mod asked.
	SteamRefused *SteamRefused `json:"steam_refused,omitempty"`
	ModsFolder   string        `json:"mods_folder,omitempty"`
}

// SteamRefused is steam-refused.json: how often a Steam library was asked for, and by whom.
type SteamRefused struct {
	Count   int           `json:"count"`
	Callers []SteamCaller `json:"callers"`
}

// SteamCaller is one method that asked for a Steam library.
type SteamCaller struct {
	Library string `json:"library"`
	// Folder: the entry of the run's Mods folder its assembly is in; "" for the game's own.
	Folder string `json:"folder,omitempty"`
	// PackageID, Mod: the Mod that entry is; the caller of Run knows it.
	PackageID string `json:"package_id,omitempty"`
	Mod       string `json:"mod,omitempty"`
	Assembly  string `json:"assembly"`
	Method    string `json:"method,omitempty"`
	Count     int    `json:"count"` // at least: the hook stops looking after 500 refusals
}

// SteamRefusedMark is in the message of every exception a refused load throws (testhook/).
const SteamRefusedMark = "RimArcho runs this test without Steam"

// SelfCheck is the hook's answer to the cost-list and recipe self-checks.
type SelfCheck struct {
	Issues    []SelfCheckIssue `json:"issues"`
	Total     int              `json:"total"`
	Truncated bool             `json:"truncated,omitempty"`
	Error     string           `json:"error,omitempty"`
}

type SelfCheckIssue struct {
	PackageID string `json:"package_id"`
	Official  bool   `json:"official"`
	DefType   string `json:"def_type"`
	Def       string `json:"def"`
	Field     string `json:"field"`
	Issue     string `json:"issue"`
}

// Key identifies an issue across runs.
func (i SelfCheckIssue) Key() string {
	return i.DefType + "|" + i.Def + "|" + i.Field + "|" + i.Issue
}

// hookResponse is response.json.
type hookResponse struct {
	SteamInitialized *bool      `json:"steam_initialized"`
	ProgramState     string     `json:"program_state"`
	Shot             string     `json:"shot"`
	ShotError        string     `json:"shot_error"`
	Check            *SelfCheck `json:"check"`
	Error            string     `json:"error"`
}

// hookFiles are the files the hook reads and writes in the run folder; each run starts without them.
var hookFiles = []string{"hook-ready.json", "steam-skipped.json", "steam-refused.json", "hook-error.txt", "request.txt", "response.json"}

// offlineHook writes the hook into the run folder and names it, with the run's Mods folder and
// Harmony, in the game's environment only. The console hook (utf8Console) stays first.
func offlineHook(cmd *exec.Cmd, runDir string, off *Offline) error {
	for _, name := range hookFiles {
		if err := os.Remove(filepath.Join(runDir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	path := filepath.Join(runDir, testHookName)
	if err := os.WriteFile(path, testHook, 0o644); err != nil {
		return fmt.Errorf("gametest: write test hook: %w", err)
	}
	env := cmd.Env
	if env == nil {
		env = cmd.Environ()
	}
	out := env[:0:0]
	hooks := ""
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(k) {
		case "DOTNET_STARTUP_HOOKS":
			hooks = v
			continue
		case "ARCHO_TESTRUN_DIR", "ARCHO_TESTRUN_MODS", "ARCHO_TESTRUN_HARMONY":
			continue
		}
		out = append(out, kv)
	}
	if hooks != "" {
		hooks += string(os.PathListSeparator)
	}
	cmd.Env = append(out, "DOTNET_STARTUP_HOOKS="+hooks+path,
		"ARCHO_TESTRUN_DIR="+runDir, "ARCHO_TESTRUN_MODS="+off.Mods, "ARCHO_TESTRUN_HARMONY="+off.Harmony)
	return nil
}

// checkOffline updates the evidence from the hook's files. It reports false when the run must
// stop now: the hook refused the game, or the game wrote output without the hook having patched
// it first (the hook runs before Main, so its file comes before any game output).
func (g *gameRun) checkOffline() bool {
	ev, dir := g.result.Offline, g.o.RunDir
	if ev == nil {
		return true
	}
	if b, err := os.ReadFile(filepath.Join(dir, "hook-error.txt")); err == nil {
		ev.Hook, ev.Error = "failed", strings.TrimSpace(string(b))
		return false
	}
	if ev.Hook != "patched" {
		if b, err := os.ReadFile(filepath.Join(dir, "hook-ready.json")); err == nil {
			var r struct {
				Mods string `json:"mods_folder"`
			}
			if json.Unmarshal(b, &r) == nil {
				ev.Hook, ev.ModsFolder = "patched", r.Mods
			}
		}
	}
	if !ev.SteamSkipped {
		if _, err := os.Stat(filepath.Join(dir, "steam-skipped.json")); err == nil {
			ev.SteamSkipped = true
		}
	}
	g.readRefused()
	if lib := steamLibraryLoaded(g.proc.Pid()); lib != "" {
		ev.SteamLibrary = lib
		return false
	}
	if ev.Hook != "patched" {
		if st, err := g.stdout.Stat(); err == nil && st.Size() > 0 {
			return false
		}
	}
	return true
}

// readRefused takes over the hook's list of refused loads.
func (g *gameRun) readRefused() {
	if ev := g.result.Offline; ev != nil {
		if r := ReadSteamRefused(g.o.RunDir); r != nil {
			ev.SteamRefused = r
		}
	}
}

// ReadSteamRefused is the hook's list in a game's run folder; nil when no load was refused.
func ReadSteamRefused(dir string) *SteamRefused {
	b, err := os.ReadFile(filepath.Join(dir, "steam-refused.json"))
	if err != nil {
		return nil
	}
	var r SteamRefused
	if json.Unmarshal(b, &r) != nil || r.Count == 0 {
		return nil
	}
	return &r
}

// offlineStatus is the status of an offline run that had to stop, or "".
func offlineStatus(ev *OfflineEvidence) string {
	switch {
	case ev == nil:
		return ""
	case ev.SteamLibrary != "":
		return "steam-touched"
	case ev.Hook != "patched":
		if ev.Hook == "" {
			ev.Hook = "missing"
		}
		return "offline-failed"
	}
	return ""
}

// The hook consumes request.txt as soon as it exists. Publish only a closed,
// complete file so it cannot answer before the check line has been written.
func publishHookFile(path, contents string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "hook-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(contents)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// ask writes a request for the hook (a screenshot named for step, and with check the
// self-checks) and waits up to wait for its answer and the screenshot.
func (g *gameRun) ask(step string, check bool, wait time.Duration) {
	if g.result.Offline == nil || g.result.Offline.Hook != "patched" {
		return
	}
	dir := g.o.RunDir
	shot := filepath.Join(dir, "screenshot-"+step+".png")
	req := "shot=" + shot + "\n"
	if DisplaysOff(g.o.DisplaysOff) {
		shot, req = "", ""
		g.result.ShotSkipped = DisplaysOffNote
		if !check {
			return
		}
	}
	if check {
		req += "check=1\n"
	}
	os.Remove(filepath.Join(dir, "response.json"))
	if publishHookFile(filepath.Join(dir, "request.txt"), req) != nil {
		return
	}
	end := time.Now().Add(wait)
	var resp *hookResponse
	for time.Now().Before(end) && !g.exitedEarly() {
		if b, err := os.ReadFile(filepath.Join(dir, "response.json")); err == nil {
			var r hookResponse
			if json.Unmarshal(b, &r) == nil {
				resp = &r
				break
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	os.Remove(filepath.Join(dir, "request.txt"))
	if resp == nil {
		return
	}
	if step == "timeout" {
		g.result.State = resp.ProgramState
	}
	if resp.SteamInitialized != nil {
		g.result.Offline.SteamInitialized = resp.SteamInitialized
	}
	if resp.Check != nil {
		g.result.SelfCheck = resp.Check
	} else if check {
		g.result.SelfCheck = &SelfCheck{Error: "the hook did not run the self-checks"}
		if resp.Error != "" {
			g.result.SelfCheck.Error = resp.Error
		}
	}
	if shot == "" || resp.Shot == "" || resp.ShotError != "" {
		return
	}
	// The game writes the screenshot at the end of a frame: wait until its size settles.
	var size int64 = -1
	for shotEnd := time.Now().Add(ShotWait); time.Now().Before(shotEnd) && !g.exitedEarly(); {
		if st, err := os.Stat(shot); err == nil && st.Size() > 0 {
			if st.Size() == size {
				g.result.Screenshots = append(g.result.Screenshots, shot)
				return
			}
			size = st.Size()
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// exitedEarly reports whether the game has exited while RimArcho waits for the hook.
func (g *gameRun) exitedEarly() bool {
	select {
	case err := <-g.done:
		g.done <- err // leave it for wait
		return true
	default:
		return false
	}
}

// checkHooksAllowed refuses a game whose runtime configuration turns .NET startup hooks off:
// the hook would not run, and the game would start Steam first thing in Main (20 §2).
func checkHooksAllowed(gameRoot string) error {
	b, err := os.ReadFile(filepath.Join(gameRoot, "RimWorld.runtimeconfig.json"))
	if os.IsNotExist(err) {
		return nil // the runtime's default: hooks run
	}
	if err != nil {
		return fmt.Errorf("gametest: read the game's runtime configuration: %w", err)
	}
	var rc struct {
		RuntimeOptions struct {
			ConfigProperties map[string]any `json:"configProperties"`
		} `json:"runtimeOptions"`
	}
	if err := json.Unmarshal(b, &rc); err != nil {
		return fmt.Errorf("gametest: read the game's runtime configuration: %w", err)
	}
	switch v := rc.RuntimeOptions.ConfigProperties["System.StartupHookProvider.IsSupported"].(type) {
	case bool:
		if !v {
			return fmt.Errorf("gametest: this game build turns .NET startup hooks off, so it cannot be kept off Steam; give --online to run it with Steam")
		}
	case string:
		if strings.EqualFold(v, "false") {
			return fmt.Errorf("gametest: this game build turns .NET startup hooks off, so it cannot be kept off Steam; give --online to run it with Steam")
		}
	}
	return nil
}

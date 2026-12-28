package app

// RimArcho updating itself (17 §5.1): the "self" check reads release metadata;
// installs use a verified archive after manual confirmation or explicit beta enrollment,
// waits until no other RimArcho runs from the program folder, swaps the files and checks
// the new program before the surface restarts it. The data folder is never touched.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/buildinfo"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/updatechannel"
)

// UpdateDirName is the folder inside the program folder that holds the download, the
// unpacked new files and the old files moved aside; on the program's volume so the swap
// is renames only (17 §5.1, 02 §1).
const UpdateDirName = selfupdate.UpdateDir

// UpdatedFromEnv carries the pid of the process that installed an update to the program it
// restarted: the new one waits for it to exit before removing the old files.
const UpdatedFromEnv = "RIMARCHO_UPDATED_FROM"

// SelfUpdate is meta "self-update": the newest release the last check found.
type SelfUpdate struct {
	Source   string                       `json:"source,omitempty"`
	Fallback string                       `json:"fallback,omitempty"`
	Checked  time.Time                    `json:"checked"`
	Release  *selfupdate.Release          `json:"release,omitempty"`
	State    string                       `json:"state"`
	Sources  []updatechannel.SourceResult `json:"sources"`
	Manual   string                       `json:"manual,omitempty"` // Version whose automatic download failed.
	// FallbackOff: the last check failed because GitHub could not be reached with fallback
	// network off, so no mirror was tried (17 §2.2); the interfaces advise turning it on.
	FallbackOff bool `json:"fallback_off,omitempty"`
}

// SelfVersionNow is the running version ("dev" for a plain go build).
func (a *App) SelfVersionNow() string {
	if a.SelfVersion != "" {
		return a.SelfVersion
	}
	return buildinfo.Version
}

// SelfUpdateInfo reads the last check.
func (a *App) SelfUpdateInfo() SelfUpdate {
	var s SelfUpdate
	_ = json.Unmarshal([]byte(a.Store.Meta("self-update")), &s)
	return s
}

// SelfUpdatePending also permits the matching stable base after leaving Network Beta. It is worked
// out against the running version each time, so a record made before an update stops
// counting once the new version runs.
func (a *App) SelfUpdatePending() *selfupdate.Release {
	r := a.SelfUpdateInfo().Release
	if !a.selfCandidate(r) {
		return nil
	}
	return r
}

// selfPrerelease: a prerelease build also looks at newer prereleases; a stable build only
// at stable releases (the channel follows the running version).
func selfPrerelease(v string) bool {
	_, pre, _ := strings.Cut(strings.SplitN(v, "+", 2)[0], "-")
	return pre != ""
}

// UpdateAPIEnv replaces GitHub's API root (a test release server in the VM, 17 §5.1).
const UpdateAPIEnv = "RIMARCHO_UPDATE_API"

func (a *App) selfClient() *selfupdate.Client {
	api := a.SelfUpdateAPI
	if api == "" {
		api = os.Getenv(UpdateAPIEnv)
	}
	c := &selfupdate.Client{API: api, UserAgent: UserAgent, Steady: steadyClient}
	if emit := a.operationObserver(); emit != nil {
		c.Observe = func(raw, op string) func(error) { return netcfg.Work(raw, op, "network", emit) }
	}
	if a.HTTP != nil {
		c.HTTP = a.HTTP
	}
	return c
}

// CheckSelfUpdate asks the selected source and records it; it never downloads.
// It is the automatic "self" check and `archo update --check`.
func (a *App) CheckSelfUpdate(ctx context.Context) (int, string, error) {
	cur := a.SelfVersionNow()
	if _, ok := selfupdate.Compare(cur, cur); !ok {
		return 0, "development build", nil
	}
	s := a.SelfUpdateInfo()
	var r *selfupdate.Release
	var err error
	source := "GitHub"
	s.Sources = nil
	beta := a.NetworkBetaChosen()
	leaving := a.LeavingNetworkBeta()
	if !beta && runtime.GOOS == "windows" && a.Store.Meta("cfg:updates.source") != "github" && !selfPrerelease(cur) {
		var report updatechannel.Report
		// GitHub's release metadata never comes through an automatic mirror (17 §2.2).
		report, err = updatechannel.Check(netcfg.WithoutAutoMirror(ctx), updatechannel.Options{
			GitHub: *a.selfClient(), HTTP: a.HTTP, SteamAPI: a.SteamAPI, Lanzou: a.selfLanzou(),
		})
		s.Sources = report.Sources
		if err == nil {
			var names []string
			for _, result := range report.Sources {
				if result.Status == "ok" && result.Version == report.Version {
					names = append(names, map[string]string{"github": "GitHub", "monitor": "Monitor", "lanzou": "Lanzou"}[result.Source])
				}
			}
			source = strings.Join(names, ", ")
			r = mirrorSelfRelease(report.Version)
			if report.GitHub != nil && report.GitHub.Version == report.Version {
				r = report.GitHub
				// Keep GitHub's metadata even if its assets are incomplete; the
				// exact version may still be installable from Lanzou (17 §5.1).
				if r.Installable() != nil {
					r.Mirror = true
					if r.Zip.Name == "" {
						r.Zip.Name = selfupdate.ZipName(r.Version, "windows", "amd64")
					}
				}
			}
		}
	} else {
		client := a.selfClient()
		client.NetworkBeta = beta
		r, err = client.Latest(netcfg.WithoutAutoMirror(ctx), beta || (selfPrerelease(cur) && !leaving))
		if beta && err != nil && ctx.Err() == nil {
			r, err = a.selfClient().Latest(netcfg.WithoutAutoMirror(ctx), false)
		}
		if err != nil && !errors.Is(err, selfupdate.ErrNoRelease) && ctx.Err() == nil && !leaving && netcfg.AutoMirrorsOn() {
			if mr, merr := a.selfMirrorLatest(ctx, !beta && selfPrerelease(cur)); merr == nil {
				r, err = mr, nil
			}
		}
		result := updatechannel.SourceResult{Source: "github", Status: "ok"}
		if err != nil {
			result.Status, result.Error = "failed", "GitHub release lookup failed"
			if advice := netcfg.Advice(err); advice != "" {
				result.Error += " (" + advice + ")"
			}
			if !errors.Is(err, selfupdate.ErrNoRelease) {
				// the check says the few words; the raw error stays behind them (decision
				// 2026-12-11 Q3): in the record (archo update --check) and the task's details
				result.Detail = err.Error()
				err = &DetailError{Short: result.Error, Raw: err}
			}
		} else {
			result.Version, result.HasChecksum, result.Via = r.Version, r.Sum.URL != "", r.Via
			if r.Via != "" {
				source = "a GitHub mirror (" + r.Via + ")"
			}
		}
		s.Sources = []updatechannel.SourceResult{result}
	}
	if verified := a.checkSignedAlternative(ctx, r, err); verified != nil {
		source, r, err = "Steam", verified, nil
		s.Sources = append(s.Sources, updatechannel.SourceResult{Source: "steam", Status: "ok", Version: r.Version, HasChecksum: true})
	}
	s.Checked = a.Now().UTC()
	s.FallbackOff = netcfg.GitHubFallbackOff(err)
	switch {
	case errors.Is(err, selfupdate.ErrNoRelease):
		s.Release, s.State, err = nil, "no release published yet", nil
		s.Source, s.Fallback = source, ""
	case err != nil:
		// The last known release stays; where an earlier check found it is not this check's.
		s.State, s.Source = "check unavailable offline", ""
	default:
		s.Release, s.State = r, "up to date"
		s.Source, s.Fallback = source, ""
		if s.Manual != "" && selfupdate.Newer(s.Manual, r.Version) {
			s.Manual = ""
		}
		if a.selfCandidate(r) {
			s.State = "new version available"
		}
	}
	b, _ := json.Marshal(s)
	if e := a.Store.SetMeta("self-update", string(b)); e != nil {
		err = errors.Join(err, e)
	}
	pending := 0
	if a.SelfUpdatePending() != nil {
		pending = 1
	}
	return pending, s.State, err
}

// SelfProgramDir is the folder this program runs from.
func (a *App) SelfProgramDir() (string, error) {
	if a.SelfProgram != "" {
		return a.SelfProgram, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Dir(exe), nil
}

// SelfUpdateStep is one report of a running install.
type SelfUpdateStep struct {
	Phase       string // "download", "unpack", "wait", "replace", "check"
	Done, Total int64
	Others      []*GameRun // phase "wait": the other RimArcho processes in the program folder
}

// SelfUpdateResult says what was installed.
type SelfUpdateResult struct {
	From, To string
	Program  string // the folder the new programs run from (inside the bundle on macOS)
}

// OtherArchoIn lists the RimArcho processes other than this one that run from dir. This
// process's own background helpers are not others: a self-update stops them.
func (a *App) OtherArchoIn(dir string) []*GameRun {
	if a.SelfOthers != nil {
		return a.SelfOthers(dir)
	}
	var out []*GameRun
	for _, r := range archoProcesses() {
		if r.PID != os.Getpid() && !backgroundHelpers.has(r.PID) && env.PathKey(filepath.Dir(r.Exe)) == env.PathKey(dir) {
			out = append(out, r)
		}
	}
	return out
}

// ErrUpdateBusy: another RimArcho is installing the update from the same program folder.
var ErrUpdateBusy = errors.New("Another RimArcho is already installing the update")

// InstallSelfUpdate installs the pending release after the player confirmed it (02 §1).
// The download and unpacking happen first; the files are swapped only once no other
// RimArcho runs from the program folder (it waits, reporting them, until ctx ends). The
// new archo must then report the new version, or the old files are put back. The caller
// restarts the program; the data folder is not touched.
func (a *App) InstallSelfUpdate(ctx context.Context, step func(SelfUpdateStep)) (*SelfUpdateResult, error) {
	return a.installSelfUpdate(ctx, "", "", step, nil)
}

// InstallSelfUpdateFrom stages a player-picked ZIP without changing the original.
// It shares the automatic install's lock, journal, checks and rollback (17 §5.1).
func (a *App) InstallSelfUpdateFrom(ctx context.Context, zipPath string, step func(SelfUpdateStep)) (*SelfUpdateResult, error) {
	if strings.TrimSpace(zipPath) == "" {
		return nil, errors.New("choose a release ZIP")
	}
	return a.installSelfUpdate(ctx, zipPath, "", step, nil)
}

// InstallSelfUpdateTo installs the pending release (or the picked ZIP) into the folder to
// instead of the program folder, for a RimArcho that runs from the root of the player's
// Desktop, Downloads or Documents folder (selfmove.go). The new copy removes the old
// release entries there when it starts.
func (a *App) InstallSelfUpdateTo(ctx context.Context, zipPath, to string, step func(SelfUpdateStep)) (*SelfUpdateResult, error) {
	if strings.TrimSpace(to) == "" {
		return nil, errors.New("choose the folder to install RimArcho into")
	}
	return a.installSelfUpdate(ctx, zipPath, to, step, nil)
}

func (a *App) installSelfUpdate(ctx context.Context, picked, to string, step func(SelfUpdateStep), ready *PreparedBeta) (res *SelfUpdateResult, err error) {
	// The operation log (13 §1.3) records the attempt once a release was chosen: refused
	// while nothing changed, failed or rolled back after the files began to change.
	var o *opRun
	defer func() {
		if o == nil && err != nil && a.Ops != nil && !errors.Is(err, ErrUpdateBusy) {
			o = a.opStart(false, func() oplog.Row { return oplog.Row{Op: oplog.UpdateApply, Subject: "RimArcho " + a.SelfVersionNow()} })
		}
		detail := ""
		if res != nil {
			detail = res.From + " → " + res.To
		}
		o.end(err, detail)
	}()
	if err := a.selfUpdateRefusal(); err != nil {
		return nil, err
	}
	to, from, err := a.selfMoveTarget(to)
	if err != nil {
		return nil, err
	}
	if step == nil {
		step = func(SelfUpdateStep) {}
	}
	cur := a.SelfVersionNow()
	r, err := a.updateTarget(picked, ready)
	if err != nil {
		return nil, err
	}
	o = a.opStart(false, func() oplog.Row {
		return oplog.Row{Op: oplog.UpdateApply, Subject: "RimArcho " + r.Version, Target: picked}
	})
	if err := r.Installable(); err != nil {
		return nil, fmt.Errorf("%w; download it from %s", err, r.Page)
	}
	inst, err := a.selfInstallInto(to)
	if err != nil {
		return nil, err
	}
	program := inst.Root
	dir := filepath.Join(program, UpdateDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("Can't write to the program folder %s. Download the new version from %s.", program, r.Page)
	}
	release, ok := lockUpdate(filepath.Join(dir, "lock"))
	if !ok {
		return nil, ErrUpdateBusy
	}
	defer release()
	// A swap an earlier process was killed in comes first: its folders must stay.
	switch done, err := a.resumeSelfSwap(inst, dir); {
	case err != nil:
		return nil, fmt.Errorf("an earlier update of RimArcho was cut short and cannot be finished or undone; nothing was changed: %w", err)
	case done != "":
		return &SelfUpdateResult{From: cur, To: done, Program: inst.Programs}, nil
	}

	var zip string
	if ready != nil {
		zip, err = ready.verified(ctx, inst)
	} else if picked != "" {
		zip, err = a.stageSelfUpdate(ctx, r.Version, picked, filepath.Join(dir, "download"), step)
	} else {
		zip, err = a.downloadSelfUpdate(ctx, r, filepath.Join(dir, "download"), step)
	}
	if err != nil {
		if errors.Is(err, selfupdate.ErrChecksum) && !errors.Is(err, ErrSelfDownloadManual) {
			return nil, fmt.Errorf("The downloaded RimArcho %s does not match its checksum. Nothing was changed.", r.Version)
		}
		return nil, fmt.Errorf("Download failed. Nothing was changed: %w", err)
	}
	step(SelfUpdateStep{Phase: "unpack"})
	stage := filepath.Join(dir, "new-"+r.Version)
	if err := os.RemoveAll(stage); err != nil {
		return nil, err
	}
	if err := inst.extract(zip, stage); err != nil {
		return nil, fmt.Errorf("the release archive cannot be used; nothing was changed: %w", err)
	}
	if err := inst.prepareStage(stage); err != nil {
		os.RemoveAll(stage)
		return nil, fmt.Errorf("the release archive cannot be used; nothing was changed: %w", err)
	}
	journal := filepath.Join(dir, swapJournalName)
	defer func() {
		// A journal left by a failed rollback needs the staged files for the next try.
		if _, err := os.Stat(journal); errors.Is(err, os.ErrNotExist) {
			os.RemoveAll(stage)
		}
	}()

	if err := a.waitForUpdate(ctx, inst, step, ready); err != nil {
		return nil, err
	}
	if !a.selfCandidate(r) && (selfupdate.NetworkBuild(cur) || selfupdate.NetworkBuild(r.Version)) {
		return nil, errors.New("Update channel changed. Check for updates again.")
	}

	// From here the files change: closing the window waits for this part (WaitSelfSwap),
	// and the version check does not stop with ctx, so a swap ends whole or rolled back.
	swapping.Add(1)
	defer swapping.Done()
	step(SelfUpdateStep{Phase: "replace"})
	o.begin()
	o.note(func(r *oplog.Row) { r.Target = program })
	old := filepath.Join(dir, fmt.Sprintf("old-%s-%d", cur, time.Now().UnixNano()))
	swap, err := inst.apply(stage, old, journal, r.Version)
	if half := (*selfupdate.NotRestored)(nil); errors.As(err, &half) {
		return nil, fmt.Errorf("Couldn't replace the program files, and some could not be put back. They are in %s; the next start puts them back: %w", old, err)
	}
	if err != nil {
		return nil, fmt.Errorf("Couldn't replace the program files. RimArcho %s is unchanged: %w", cur, err)
	}
	step(SelfUpdateStep{Phase: "check"})
	if err := a.checkNewProgram(inst.archo(), r.Version); err != nil {
		rb := swap.Rollback()
		a.logRollback(program, cur, r.Version, err, rb)
		if rb != nil {
			return nil, fmt.Errorf("the new program did not start (%s), and putting RimArcho %s back failed: %w; the old files are in %s, and the next start tries again", err.Error(), cur, rb, old)
		}
		return nil, fmt.Errorf("The new program did not start, so RimArcho %s was restored: %w", cur, err)
	}
	if err := swap.Commit(); err != nil {
		return nil, fmt.Errorf("RimArcho %s is installed, but its update record cannot be removed: %w", r.Version, err)
	}
	if from != "" {
		_ = a.Store.SetMeta(selfMovedFromKey, from)
	}
	a.recordSelfInstalled(r.Version)
	a.cleanSelfWorkshop()
	return &SelfUpdateResult{From: cur, To: r.Version, Program: inst.Programs}, nil
}

// selfUpdateRefusal: this installation cannot replace its own files (a platform without
// self-update, a Steam Workshop folder, a Linux package, a Mac program outside its bundle
// or one macOS translocated, or a folder this user cannot write).
func (a *App) selfUpdateRefusal() error {
	if !SelfUpdateSupported() {
		return errors.New("update RimArcho manually: " + a.SelfUpdateInstructions())
	}
	programDir, err := a.SelfProgramDir()
	if err != nil {
		return err
	}
	if _, ok := selfupdate.InWorkshopFolder(programDir); ok {
		return errors.New("RimArcho cannot update in a Steam Workshop folder. Open RimArcho.exe to move it first.")
	}
	if how := a.SelfUpdateInstructions(); how != "" {
		return fmt.Errorf("update RimArcho manually (%s): %s", programDir, how)
	}
	return nil
}

// pickedSelfRelease is the release a player-picked archive installs: the version its name
// gives, else the pending one; it must be newer than cur and for this platform.
func pickedSelfRelease(cur, picked string, pending *selfupdate.Release) (*selfupdate.Release, error) {
	name := filepath.Base(picked)
	if other := manualOtherPlatform(name); other != "" {
		return nil, fmt.Errorf("%s is the %s release; choose %s", name, other, selfupdate.ArchiveName("<version>", runtime.GOOS, runtime.GOARCH))
	}
	version := manualSelfVersion(name)
	if version == "" && pending != nil {
		version = pending.Version
	}
	if !selfupdate.Newer(cur, version) {
		return nil, fmt.Errorf("the selected ZIP must name a version newer than RimArcho %s; check for updates if its filename has no version", cur)
	}
	return mirrorSelfRelease(version), nil
}

// swapJournalName is the swap's record in the update folder (selfupdate.ApplyRelease):
// present only while program files are being replaced or put back.
const swapJournalName = "swap.json"

// checkNewProgram runs the new archo and requires version want (17 §5.1 step 6).
func (a *App) checkNewProgram(archo, want string) error {
	versionOf := a.SelfVersionOf
	if versionOf == nil {
		versionOf = selfupdate.VersionOf
	}
	got, err := versionOf(context.Background(), archo)
	if err == nil && got != want {
		err = fmt.Errorf("it reports version %q", got)
	}
	return err
}

func (a *App) recordSelfInstalled(version string) {
	if !selfupdate.NetworkBuild(version) {
		_, _ = a.Store.DB.Exec("UPDATE meta SET value='off' WHERE key='cfg:network.beta' AND value='off:2'")
	}
	info := a.SelfUpdateInfo()
	info.Manual = ""
	b, _ := json.Marshal(info)
	_ = a.Store.SetMeta("self-update", string(b))
	s := a.AutomaticStatus("self")
	if s.Kind != "" && !s.Checked.IsZero() {
		s.Pending, s.State = 0, "installed "+version
		b, _ := json.Marshal(s)
		_ = a.Store.SetMeta("automatic:self", string(b))
	}
}

// resumeSelfSwap settles a swap a killed process left (its journal), with the update lock
// held. A replacement is carried forward and checked like an install: the files were
// verified before it began, and the new program may already have upgraded the database,
// which the old one cannot open. Only a new program that does not start is rolled back.
// done is the version now installed when the swap was finished; an error means the
// journal stays and the folders it needs must not be removed.
func (a *App) resumeSelfSwap(inst selfInstall, dir string) (done string, err error) {
	journal := filepath.Join(dir, swapJournalName)
	if _, err := os.Stat(journal); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	swapping.Add(1)
	defer swapping.Done()
	swap, state, err := selfupdate.Resume(journal)
	if swap == nil {
		return "", err
	}
	if err == nil && state == selfupdate.SwapReplacing {
		if err = a.checkNewProgram(inst.archo(), swap.Version); err == nil {
			if err := swap.Commit(); err != nil {
				return "", err
			}
			a.recordSelfInstalled(swap.Version)
			return swap.Version, nil
		}
	}
	rb := swap.Rollback()
	a.logRollback(inst.Root, "", swap.Version, err, rb)
	if rb != nil {
		return "", errors.Join(err, rb)
	}
	os.RemoveAll(swap.Stage)
	return "", nil
}

var swapping sync.WaitGroup

// WaitSelfSwap waits up to limit for a running swap of the program files to finish (or roll
// back), so closing RimArcho never leaves them half replaced.
func WaitSelfSwap(limit time.Duration) {
	done := make(chan struct{})
	go func() { swapping.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(limit):
	}
}

// CleanSelfUpdate removes what an earlier install left in the program folder (the old
// files, unpacked folders and downloads) when no install is running. A swap a killed
// process left is settled first (resumeSelfSwap); while it cannot be, nothing is removed. A file still in use
// stays for the next start. With UpdatedFromEnv set it first waits up to ten seconds for
// that process, which held the old files, to exit.
func (a *App) CleanSelfUpdate() {
	if !SelfUpdateSupported() || !a.SelfUpdateInstallable() {
		return // a package or a folder this user cannot write keeps what is there
	}
	a.cleanSelfWorkshop()
	a.finishSelfMove()
	inst, err := a.selfInstallDir()
	if err != nil {
		return
	}
	dir := filepath.Join(inst.Root, UpdateDirName)
	if _, err := os.ReadDir(dir); err != nil {
		return
	}
	if pid := os.Getenv(UpdatedFromEnv); pid != "" {
		waitExit(pid, 10*time.Second)
		os.Unsetenv(UpdatedFromEnv) // not for this program's children
	}
	release, ok := lockUpdate(filepath.Join(dir, "lock"))
	if !ok {
		return
	}
	defer release()
	// A swap cut short is finished (or undone) before anything is removed; one that
	// cannot be keeps the old and new files it needs for the next start.
	if _, err := a.resumeSelfSwap(inst, dir); err != nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		n := e.Name()
		if n == "download" || strings.HasPrefix(n, "old-") || strings.HasPrefix(n, "new-") {
			os.RemoveAll(filepath.Join(dir, n))
		}
	}
}

// selfRequired are the programs the new release must have: both on Windows; on Linux
// archo, and also the window (rimarcho) when it is installed, since restarting needs it
// and a release without it would remove it (17 §5). The Mac bundle has both
// (selfupdate.ExtractMac).
func selfRequired(program string) []string {
	programs := selfupdate.Programs(runtime.GOOS)
	if runtime.GOOS == "windows" {
		return programs
	}
	required := programs[:1]
	for _, p := range programs[1:] {
		if _, err := os.Stat(filepath.Join(program, p)); err == nil {
			required = append(required, p)
		}
	}
	return required
}

// SelfRestartProgram is the program to start after an update: the new copy of the one
// running (RimArcho.exe for the window, archo.exe for the TUI) in program, the folder the
// programs run from (SelfUpdateResult.Program).
func SelfRestartProgram(program string) string {
	var names []string
	for _, p := range selfupdate.Programs(runtime.GOOS) {
		names = append(names, path.Base(p))
	}
	exe, err := os.Executable()
	name := filepath.Base(exe)
	if err != nil || !slices.ContainsFunc(names, func(f string) bool { return strings.EqualFold(f, name) }) {
		name = names[0]
	}
	return filepath.Join(program, name)
}

// DetailError is a failure in a few words (Error) with the raw error behind it (Detail,
// Unwrap): a task's line and the status line say the words, the task's details keep the raw
// error to copy (decision 2026-12-11 Q3: "GitHub release lookup failed", not Go's
// `Get "https://…": dial tcp …`).
type DetailError struct {
	Short string
	Raw   error
}

func (e *DetailError) Error() string { return e.Short }
func (e *DetailError) Unwrap() error { return e.Raw }

// Detail is the raw error.
func (e *DetailError) Detail() string { return e.Raw.Error() }

// ErrorDetail is the raw error behind a DetailError in err ("" when there is none).
func ErrorDetail(err error) string {
	var d *DetailError
	if errors.As(err, &d) {
		return d.Detail()
	}
	return ""
}

func (a *App) waitForUpdate(ctx context.Context, inst selfInstall, step func(SelfUpdateStep), ready *PreparedBeta) error {
	if ready != nil {
		return a.checkBetaExit(ctx, inst, ready)
	}
	poll := a.SelfWaitPoll
	if poll <= 0 {
		poll = time.Second
	}
	for {
		backgroundHelpers.stop() // a background security read or scan resumes after the restart
		others := a.OtherArchoIn(inst.Programs)
		if len(others) == 0 {
			return nil
		}
		step(SelfUpdateStep{Phase: "wait", Others: others})
		select {
		case <-ctx.Done():
			return fmt.Errorf("Stopped while waiting for the other RimArcho to close. Nothing was changed (the download is kept): %w", ctx.Err())
		case <-time.After(poll):
		}
	}
}

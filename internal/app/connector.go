package app

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// The Windows release build binds this exact component to both executables.
// Development builds never trust an arbitrary helper found on PATH.
var workshopDigest string

const workshopAsset = "RimArcho.Workshop-win-x64.exe"
const maxConnector = 128 << 20

const connectorPatience = 90 * time.Second

func checkedConnector(name, digest string) bool {
	return digest != "" && connectorChecksum(name) == digest
}

func connectorChecksum(name string) string {
	st, e := os.Lstat(name)
	if e != nil || !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > maxConnector {
		return ""
	}
	f, e := os.Open(name)
	if e != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, maxConnector+1))
	if e != nil || n != st.Size() {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (a *App) connectorExe(ctx context.Context) (string, error) {
	if err := a.ConnectorIssue(); err != nil {
		return "", err
	}
	if project := a.connectorProject(); project != "" {
		return a.localConnector(ctx, project, true)
	}
	name := filepath.Join(a.cacheDir("workshop-connector"), workshopDigest+".exe")
	if checkedConnector(name, workshopDigest) {
		return name, nil
	}
	if err := a.provisionConnector(ctx, name); err != nil {
		return "", err
	}
	return name, nil
}

// PrepareConnector downloads RSC's program when it is not here yet, for as long as that
// takes: a page's own time limit starts after it.
func (a *App) PrepareConnector(ctx context.Context) error {
	_, err := a.connectorExe(ctx)
	return err
}

type connectorEvent struct {
	Rich                                                            bool
	Creator, Description, Preview                                   string
	Children, Tags                                                  []string
	Subs                                                            int
	metrics                                                         *netcfg.SteamMetrics
	Received, ReceivedTotal                                         int64
	Reason, Detail                                                  string
	sessionReused                                                   bool // local helper lifetime, never supplied by the event stream
	Added, Modified, Removed                                        int
	Code                                                            int
	Total                                                           uint32
	Name, Kind, Before, Expected, Notes                             string
	Files                                                           int
	ConnectMS                                                       *int64
	Title                                                           string
	Stage, Phase                                                    string
	ID, Manifest, Version                                           uint64
	Damaged, Chunks, Repeated, Reused, Bytes, MS, Retries, Switches int64
}

func connectorRequest(ctx context.Context, exe, dir string, ids []string, op string, manifest uint64, observe func(connectorEvent)) error {
	return connectorAction(ctx, exe, dir, ids, op, manifest, "", observe)
}

func connectorAction(ctx context.Context, exe, dir string, ids []string, op string, manifest uint64, title string, observe func(connectorEvent)) error {
	return connectorActionAt(ctx, exe, dir, ids, op, manifest, title, "", observe)
}

func connectorActionAt(ctx context.Context, exe, dir string, ids []string, op string, manifest uint64, title, library string, observe func(connectorEvent)) error {
	return connectorWithSource(ctx, exe, dir, ids, op, manifest, title, library, "", false, observe)
}

func connectorWithSource(ctx context.Context, exe, dir string, ids []string, op string, manifest uint64, title, library, basis string, inspectOnly bool, observe func(connectorEvent)) error {
	numbers := make([]uint64, len(ids))
	for i, id := range ids {
		v, err := strconv.ParseUint(id, 10, 64)
		if err != nil || v == 0 || strconv.FormatUint(v, 10) != id {
			return errors.New("invalid item")
		}
		numbers[i] = v
	}
	payload := map[string]any{"op": op, "items": numbers, "reuse": op == "download", "manifest": manifest, "title": title}
	if library != "" {
		if op != "verify" {
			return errors.New("Steam library access is read-only")
		}
		payload["verifyLibrary"] = library
	}
	if basis != "" {
		payload["basis"] = basis
	}
	if inspectOnly {
		payload["inspectOnly"] = true
	}
	if op == "verify" && basis != "" && len(numbers) == 1 {
		if batch, _ := ctx.Value(verifySessionKey{}).(*anonymousSession); batch != nil {
			return batch.run(ctx, exe, dir, numbers[0], payload, observe)
		}
	}
	if op == "compare" {
		base, err := revisionNumber(title)
		if err != nil {
			return err
		}
		payload["compare"] = base
		delete(payload, "title")
	}
	if op == "history-index" {
		payload["op"], payload["index"] = "history", true
	}
	if op == "history" {
		if offset, ok := ctx.Value(historyOffsetKey{}).(uint32); ok {
			payload["offset"] = offset
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Dir = dir
	hideWindow(cmd)
	return runConnector(ctx, cancel, cmd, op, payload, observe)
}

func connectorFileOp(op string) bool {
	switch op {
	case "game-install", "download", "account-download", "snapshot", "verify":
		return true
	}
	return false
}

func runConnector(ctx context.Context, cancel context.CancelFunc, cmd *exec.Cmd, op string, payload map[string]any, observe func(connectorEvent)) error {
	// RSC owns its own HTTP stack. Reserve one job, not a slot per chunk.
	_, free, queueErr := netcfg.BeginTransfer(ctx, connectorFileOp(op))
	if queueErr != nil {
		return queueErr
	}
	defer free()
	interactive := op == "game-install" || op == "account-login" || op == "account-download" || strings.HasPrefix(op, "collection-")
	var login playerLogin
	if interactive {
		login, _ = ctx.Value(playerLoginKey{}).(playerLogin)
		if login.path != "" {
			cmd.Env = append(cmd.Environ(), "RSC_LOGIN_FILE="+login.path)
		}
	}
	if interactive && login.prompt == nil {
		showConnectorDialog(cmd)
	}
	var input io.WriteCloser
	promptCtx, stopPrompts := context.WithCancel(ctx)
	defer stopPrompts()
	var approval <-chan struct{}
	if login.prompt != nil {
		defer login.prompt(promptCtx, SteamPrompt{Stage: "closed", Cancel: cancel})
		payload["embedded"] = true
		in, err := cmd.StdinPipe()
		if err != nil {
			return err
		}
		defer in.Close()
		input = in
	} else {
		request, _ := json.Marshal(payload)
		cmd.Stdin = bytes.NewReader(append(request, '\n'))
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	if input != nil {
		if err := json.NewEncoder(input).Encode(payload); err != nil {
			cancel()
			_ = cmd.Wait()
			return err
		}
	}
	initial := 90 * time.Second
	if interactive {
		initial = 150 * time.Second
	}
	var expired atomic.Bool
	// not scheduled: abandon a silent subprocess, not an item still reporting progress.
	watch := time.AfterFunc(initial, func() {
		expired.Store(true)
		cancel()
	})
	defer watch.Stop()
	var accountErr error
	scanner := bufio.NewScanner(pipe)
	if login.prompt != nil {
		scanner.Buffer(nil, 1<<20) // A base64 PNG can exceed the default line limit.
	}
	for scanner.Scan() {
		var ev connectorEvent
		if decodeConnectorEvent(scanner.Bytes(), &ev) != nil {
			cancel()
			break
		}
		if ev.Stage == "steam-metrics" && op != "game-install" && op != "download" {
			continue // Not part of a verification, revision or account receipt.
		}
		if ev.Stage == "approval" {
			if login.prompt == nil || approval != nil {
				cancel()
				break
			}
			watch.Reset(initial)
			approval = login.approve(promptCtx, cancel, input, bytes.Clone(scanner.Bytes()))
			continue
		}
		if interactive && ev.Stage == "account-error" {
			accountErr = connectorAccountError(ev.Phase)
			stopPrompts()
			continue
		}
		if approval != nil {
			// Only the terminal error or EOF can precede the reply. Serialize
			// subsequent callbacks with the approval callback.
			<-approval
		}
		if ev.Stage == "qr" || ev.Stage == "qr-end" {
			watch.Reset(initial)
			if login.prompt == nil || !login.handle(promptCtx, cancel, input, scanner.Bytes()) {
				cancel()
				break
			}
			continue
		}
		if ev.Stage == "search" {
			watch.Reset(90 * time.Second)
			continue
		}
		if op == "game-install" {
			watch.Reset(150 * time.Second)
		} else {
			watch.Reset(90 * time.Second)
		}
		observe(ev)
	}
	stopPrompts()
	if approval != nil {
		<-approval
	}
	if scanner.Err() != nil {
		cancel()
	}
	err = cmd.Wait()
	if accountErr != nil {
		return accountErr
	}
	if op == "game-install" && expired.Load() {
		return &DownloadError{Kind: "game-idle"}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// sweepTransfers removes the staging folders of downloads whose RimArcho was killed before its
// own cleanup: a whole Mod each, and nothing else ever looks at them. A day old, so never one
// that another process still fills.
func sweepTransfers(base string, now time.Time) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), ".archo-tmp-") {
			continue
		}
		if fi, err := e.Info(); err == nil && now.Sub(fi.ModTime()) > 24*time.Hour {
			os.RemoveAll(filepath.Join(base, e.Name()))
		}
	}
}

// Only verified items bypass SteamCMD. A failed transfer never names a live
// destination. Installation failures are final, not a second write by SteamCMD.
type connectorRunner func(context.Context, string, string, []string, string, func(connectorEvent)) error

func (d *workshopDownload) connectorBatch(run connectorRunner, exe string, ids []string, w *workshopTransfer, done map[string]workshopOutcome) error {
	if err := w.ctx.Err(); err != nil {
		w.releaseConnectorBatch(ids, d.ids, done)
		return err
	}
	sweepTransfers(d.base, time.Now())
	dir, err := os.MkdirTemp(d.base, ".archo-tmp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	retry := func(id string) {
		delete(wanted, id)
		w.again([]string{id})
	}
	versions := map[string]uint64{}
	ready := map[string]bool{}
	stats := workshopBatchStats{delivery: d.observation, start: time.Now(), phase: "login", items: map[uint64]*connectorStats{}}
	if d.observation != nil {
		d.observation.tried = true
	}
	err = run(w.ctx, exe, dir, ids, "download", func(e connectorEvent) {
		if e.Stage == "steam-metrics" {
			stats.event(e)
			return
		}
		if w.ctx.Err() != nil {
			return // The pipe may still contain events from both lanes.
		}
		id := strconv.FormatUint(e.ID, 10)
		if e.Stage == "login" {
			stats.event(e)
			return
		}
		if !wanted[id] {
			return
		}
		if e.Stage == "details" {
			if versions[id] != 0 || e.Manifest == 0 {
				retry(id)
				return
			}
			for i, it := range w.items {
				if it.Ref == "ws:"+id && e.Bytes > 0 {
					w.items[i].Size = e.Bytes
				}
			}
			stats.event(e)
			versions[id] = e.Manifest
			return
		}
		if versions[id] == 0 {
			return
		}
		switch e.Stage {
		case "manifest":
			ready[id] = true
		case "failed":
			// A manifest failure can precede the first progress event.
		case "progress", "complete":
			if !ready[id] {
				retry(id)
				return
			}
		default:
			return
		}
		stats.event(e)
		switch e.Stage {
		case "failed":
			retry(id)
		case "manifest", "progress":
			w.connectorProgress(id, e.Bytes)
		case "complete":
			if w.ctx.Err() != nil {
				return
			}
			from := filepath.Join(dir, id)
			if source.AboutState(from) != source.AboutPresent {
				retry(id)
				return
			}
			target := filepath.Join(d.base, "steamapps", "workshop", "content", env.WorkshopAppID, id)
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				retry(id)
				return
			}
			result := workshopOutcome{}
			if err := d.installConnectorItem(from, target); err != nil {
				result.err = err
			} else {
				if d.connectorManifests == nil {
					d.connectorManifests = map[string]string{}
				}
				d.connectorManifests[id] = strconv.FormatUint(versions[id], 10)
				result.confirmed = true
			}
			done[id] = result
			delete(wanted, id)
			w.outcome(id, result)
			if result.confirmed && w.confirmed != nil {
				w.confirmed(id)
			}
		}
	})
	w.releaseConnectorBatch(ids, d.ids, done)
	stats.finish(w.ctx.Err() != nil)
	if err == nil {
		return w.ctx.Err()
	}
	if stopped := w.ctx.Err(); stopped != nil && !errors.Is(err, stopped) {
		return errors.Join(stopped, err)
	}
	return err
}

// A newly installed item is already staged and verified on the destination
// volume. Move it atomically. Only existing items need the recycle/link path.
func (d *workshopDownload) installConnectorItem(from, target string) error {
	st, err := os.Lstat(target)
	if os.IsNotExist(err) {
		return os.Rename(from, target)
	}
	if err != nil {
		return err
	}
	if !st.IsDir() || source.IsLink(target) {
		return errors.New("unexpected Workshop target")
	}
	return d.a.replaceWorkshopImport(from, target)
}

// Use the same lock before and after the default SteamCMD installation.
func (a *App) workshopLockKey(exe string) string {
	if exe != "" {
		return exe
	}
	if path := a.Store.Meta("cfg:steamcmd.path"); path != "" {
		return path
	}
	return filepath.Join(a.SteamCMDDir(), deps.SteamCMDExecutable())
}

// ConnectorPreferred is a preference, never consent to network research.
func (a *App) ConnectorPreferred() bool {
	if a.Store == nil {
		return false
	}
	switch a.Store.Meta("cfg:workshop.engine") {
	case "", "connector":
		return true
	}
	return false
}

var ErrConnectorResearch = errors.New("RSC requires Improve network stability in Settings > Privacy.")

// ErrConnectorProxy points the player to the proxy preference without changing it.
var ErrConnectorProxy = errors.New("For RSC, open Settings > Accounts and network > Proxy, enter system and click Apply. No proxy server is required.")

// ConnectorIssue explains why a live RSC request cannot start. Reading a
// cached index and forgetting a login never require research permission.
func (a *App) ConnectorIssue() error {
	if err := a.connectorIssue(); err != nil {
		return err
	}
	return a.connectorProxyIssue()
}

// ConnectorAwaitsConsent: turning on Improve network stability is all that RSC still needs
// here, or it is on already. Only then may a text promise RSC for that switch.
func (a *App) ConnectorAwaitsConsent() bool {
	err := a.connectorIssue()
	return (err == nil || errors.Is(err, ErrConnectorResearch)) && a.connectorProxyIssue() == nil
}

func (a *App) connectorIssue() error {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return errors.New("RSC requires Windows x64.")
	}
	if !a.ConnectorPreferred() {
		return errors.New("SteamCMD is selected. Choose RimArcho Steam Connector in Settings.")
	}
	if digest, err := hex.DecodeString(workshopDigest); ((err != nil || len(digest) != sha256.Size) && a.connectorProject() == "") || a.Home == "" || a.SelfVersionNow() == "" {
		return errors.New("This build does not include a verified RSC component. Use a supported release.")
	}
	if !a.ResearchChosen() {
		return ErrConnectorResearch
	}
	return nil
}

func (a *App) connectorProxyIssue() error {
	if p := a.Store.Meta("cfg:network.proxy"); p != "" && p != "system" {
		return ErrConnectorProxy
	}
	return nil
}

func (a *App) standaloneConnector(login workshopAccount) bool {
	return (login.account == "anonymous" || login.anonymousFirst) && a.ConnectorIssue() == nil
}

func (d *workshopDownload) runProviders(exe, account string, w *workshopTransfer) (map[string]workshopOutcome, error) {
	a := d.a
	if account != "anonymous" || !a.ConnectorPreferred() || !a.ResearchChosen() {
		if exe == "" {
			return nil, ErrNoSteamCMD
		}
		return a.runWorkshopBatches(exe, d.base, account, d.ids, w)
	}
	session := a.workshopSession()
	parent := w.ctx
	ctx, cancel := session.request(parent)
	w.ctx = ctx
	defer func() { w.ctx = parent; cancel() }()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	done := map[string]workshopOutcome{}
	proxy := a.Store.Meta("cfg:network.proxy")
	if proxy == "" || proxy == "system" {
		// With SteamCMD at hand the Mods do not wait long for RSC's own download, which goes on.
		wait, stop := w.ctx, func() {}
		if exe != "" {
			wait, stop = context.WithTimeout(w.ctx, connectorPatience)
		}
		helper, err := a.connectorExe(wait)
		stop()
		if err == nil {
			unlock := accounts.Lock(a.workshopLockKey(exe))
			for start := 0; start < len(d.ids) && w.ctx.Err() == nil; start += workshopBatchSize {
				if d.connectorBatch(a.warmTransfer, helper, d.ids[start:min(start+workshopBatchSize, len(d.ids))], w, done) != nil {
					break
				}
			}
			unlock()
		}
	}
	if w.ctx.Err() != nil {
		return done, w.ctx.Err()
	}
	if session.life.Err() != nil {
		return done, context.Canceled
	}
	return d.remainingProviders(exe, account, w, done)
}
func (d *workshopDownload) remainingProviders(exe, account string, w *workshopTransfer, done map[string]workshopOutcome) (map[string]workshopOutcome, error) {
	a := d.a
	var pending []string
	for _, id := range d.ids {
		if _, ok := done[id]; !ok {
			pending = append(pending, id)
		}
	}
	if len(pending) == 0 {
		return done, nil
	}
	if exe == "" {
		for _, id := range pending {
			done[id] = workshopOutcome{err: errors.New("Steam Connector did not finish; install SteamCMD to retry")}
		}
		return done, nil
	}
	d.op.Notes = append(d.op.Notes, fmt.Sprintf("Steam Connector: using SteamCMD for %d remaining items.", len(pending)))
	w.again(pending)
	other, err := a.runWorkshopBatches(exe, d.base, account, pending, w)
	for id, v := range other {
		done[id] = v
	}
	return done, err
}

// Source checks reuse an already provisioned helper. Merely opening the
// library never installs software; unknown items keep the Web API path.
func (a *App) connectorDetails(ctx context.Context, ids []string) map[string]workshopAnswer {
	out := map[string]workshopAnswer{}
	exe := a.cachedWorkshopConnector(ctx)
	if exe == "" {
		return out
	}
	dir, err := os.MkdirTemp(filepath.Dir(exe), ".check-")
	if err != nil {
		return out
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// Cap the extra login cost at one session per check.
	batch := ids[:min(len(ids), workshopBatchSize)]
	wanted := map[string]bool{}
	for _, id := range batch {
		wanted[id] = true
	}
	if len(batch) > 0 {
		_ = a.warmTransfer(ctx, exe, dir, batch, "details", func(e connectorEvent) {
			id := strconv.FormatUint(e.ID, 10)
			if e.Stage == "details" && wanted[id] && e.Manifest != 0 && e.Version > 0 {
				out[id] = workshopAnswer{d: &workshopCache{ID: id, Title: e.Title, TimeUpdated: int64(e.Version), Manifest: strconv.FormatUint(e.Manifest, 10), Result: 1}}
			}
		})
	}
	return out
}

func (a *App) cachedWorkshopConnector(ctx context.Context) string {
	if a.ConnectorIssue() != nil {
		return ""
	}
	exe := filepath.Join(a.cacheDir("workshop-connector"), workshopDigest+".exe")
	if project := a.connectorProject(); project != "" {
		var err error
		exe, err = a.localConnector(ctx, project, false)
		if err != nil {
			return ""
		}
	} else if !checkedConnector(exe, workshopDigest) {
		return ""
	}
	return exe
}

type accountFailure struct{ reason string }

func (e *accountFailure) Error() string { return e.reason }

// Fixed labels only: never surface a challenge, token or raw Steam exception.
func connectorAccountError(phase string) error {
	switch phase {
	case "approval":
		return &accountFailure{"Steam Guard approval not completed: canceled, expired or unavailable"}
	case "expired":
		return &accountFailure{"Steam rejected the saved login. It was removed. Retry to scan a new Steam Guard code."}
	case "forgotten":
		return &accountFailure{"Saved Steam login forgotten. The Workshop action was not run."}
	case "changed":
		return &accountFailure{"The saved Steam login changed or is unavailable. Nothing was removed."}
	case "forget":
		return &accountFailure{"Could not forget the saved Steam login. Please retry."}
	case "sign-in":
		return &accountFailure{"Steam sign-in failed; if the login expired, run workshop forget-login and retry"}
	case "remember":
		return &accountFailure{"could not save the Steam login; retry without remembering it"}
	case "access":
		return &accountFailure{"Steam signed in but did not grant access to this Workshop item"}
	}
	return &accountFailure{"Steam account operation failed"}
}

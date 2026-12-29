package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

var gameRelease = regexp.MustCompile(`^(public|unstable|version-[0-9]+\.[0-9]+(\.[0-9]+|-latest)?)$`)

type gameEvent struct {
	Stage, Name, Build string
	Updated            int64
}

// ConnectorBranches asks Steam anonymously. Old helpers return exit 2, so
// callers can still use SteamCMD without ever starting two game transfers.
func (a *App) ConnectorBranches(ctx context.Context) []GameBranch {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	exe, err := a.connectorExe(ctx)
	if err != nil {
		return nil
	}
	cmd := exec.CommandContext(ctx, exe, "--game-branches")
	hideWindow(cmd)
	data, err := cmd.Output()
	if err != nil {
		return nil
	}
	return gameCatalog(data)
}

func gameCatalog(data []byte) []GameBranch {
	var out []GameBranch
	seen := map[string]bool{}
	for _, line := range bytes.Split(data, []byte("\n")) {
		var e gameEvent
		if json.Unmarshal(line, &e) != nil || e.Stage != "branch" || !gameRelease.MatchString(e.Name) || seen[e.Name] {
			continue
		}
		seen[e.Name] = true
		b := GameBranch{Name: e.Name, BuildID: e.Build}
		if e.Updated > 0 {
			b.Updated = time.Unix(e.Updated, 0).UTC()
		}
		if m := branchVersionRe.FindStringSubmatch(e.Name); m != nil {
			b.Version = m[1]
		}
		out = append(out, b)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Name == b.Name {
			return false
		}
		if a.Name == "public" || b.Name == "unstable" {
			return true
		}
		if b.Name == "public" || a.Name == "unstable" {
			return false
		}
		if a.Version != b.Version {
			return env.VersionLess(b.Version, a.Version)
		}
		return a.Updated.After(b.Updated)
	})
	return out
}

// GameDonor returns only a completed, registered RSC copy. The helper
// independently checks its paths and validates every chunk before reuse.
func (a *App) GameDonor() string {
	envs, _ := a.Store.Envs()
	var first string
	for _, v := range envs {
		if v.GameRoot == "" {
			continue
		}
		if st, err := os.Stat(filepath.Join(v.GameRoot, ".rimarcho", "game-294100.ready")); err == nil && st.Mode().IsRegular() {
			if v.Name == a.EnvName {
				return v.GameRoot
			}
			if first == "" {
				first = v.GameRoot
			}
		}
	}
	return first
}

func (a *App) FetchConnectorGame(ctx context.Context, s DownloadSpec, donor string, progress func(DownloadProgress)) (string, error) {
	dir, err := a.CheckDownloadDir(s.Dir)
	if err != nil {
		return "", err
	}
	if !gameRelease.MatchString(s.Branch) {
		return "", errors.New("Unknown game version")
	}
	exe, err := a.connectorExe(ctx)
	if err != nil {
		return "", err
	}
	if a.SteamPrompt == nil {
		return "", errors.New("Steam authorization window is unavailable")
	}
	ctx, cancel := context.WithCancel(a.playerContext(ctx))
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--game-ui")
	hideWindow(cmd)
	payload := map[string]any{"dir": dir, "branch": s.Branch, "source": donor}
	track := gameProgress{send: progress}
	emit := a.operationObserver()
	start := time.Now()
	err = runConnector(ctx, cancel, cmd, "game-install", payload, track.observe)
	track.report(emit, time.Since(start), err)
	if track.failure != nil && !errors.Is(err, context.Canceled) {
		return "", track.failure
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", errors.New("RimWorld download stopped. Check Steam access and choose an empty folder or the same unfinished download.")
		}
		return "", err
	}
	if !track.complete {
		return "", errors.New("RimWorld download stopped. Check Steam access and choose an empty folder or the same unfinished download.")
	}
	return dir, nil
}

type gameProgress struct {
	p        DownloadProgress
	complete bool
	failure  *DownloadError
	send     func(DownloadProgress)
	metrics  *netcfg.SteamMetrics
	phase    string
	received int64
	total    time.Duration
	last     time.Duration
	gap      time.Duration
	progress bool
}

func (g *gameProgress) observe(e connectorEvent) {
	p := &g.p
	switch e.Stage {
	case "stopped":
		if e.Reason == "InvalidDataException" {
			switch e.Detail {
			case "Not enough disk space":
				g.failure = &DownloadError{Kind: "game-space"}
			case "Different revision":
				g.failure = &DownloadError{Kind: "game-revision"}
			}
		}
		return
	case "steam-metrics":
		g.metrics = e.metrics
		return
	case "login", "resume-login":
		g.phase = "login"
		p.State = "connector"
	case "reconnect":
		g.failure = nil // A stopped attempt is not a terminal failure if RSC retries.
		g.phase = "login"
		p.State = "reconnect"
	case "logged-in":
		g.phase = "metadata"
		return
	case "plan":
		g.phase = "chunks"
		g.complete = false
		*p = DownloadProgress{State: "downloading", Total: e.Bytes}
	case "progress", "game-complete":
		g.phase = "chunks"
		// The card counts this attempt only; telemetry includes earlier attempts.
		g.received = max(e.ReceivedTotal, e.Received)
		g.total = time.Duration(e.MS) * time.Millisecond
		if e.Stage == "progress" {
			if g.progress {
				g.gap = max(g.gap, g.total-g.last)
			}
			g.last, g.progress = g.total, true
		}
		p.State = "downloading"
		p.Done = e.Received + e.Reused
		if p.Total > 0 {
			p.Percent = min(100, 100*float64(p.Done)/float64(p.Total))
		}
		g.complete = e.Stage == "game-complete" && p.Total > 0 && p.Done >= p.Total
	case "licenses", "catalog", "transfer":
		g.phase = "metadata"
		if e.Stage == "transfer" {
			g.phase = "manifest"
		}
		p.State = "verifying"
	default:
		return
	}
	if g.send != nil {
		g.send(*p)
	}
}

// The summary follows game-complete. Neither the summary nor a successful
// helper exit alone proves delivery. Count received bytes, never donor bytes.
func (g *gameProgress) report(emit func(netcfg.Performance), elapsed time.Duration, err error) {
	if emit == nil || g.metrics == nil {
		return // Old helpers did not report game downloads.
	}
	result, delivery := g.phase, "failed"
	total := elapsed
	switch {
	case errors.Is(err, context.Canceled):
		result, delivery = "canceled", "canceled"
	case err == nil && g.complete:
		result, delivery = "ok", "rsc"
		if g.total > 0 {
			total = g.total
		}
	case result == "":
		result = "login"
	}
	t := netcfg.ConnectorTiming{Bytes: g.received, Total: total, Gap: -1, Connect: -1}
	if g.gap > 0 {
		t.Gap = g.gap
	}
	p := t.Bands(result)
	g.metrics.Apply(&p, "game")
	p.Connection, p.Action = "fresh", "download"
	p.Delivered(delivery, elapsed)
	emit(p)
}

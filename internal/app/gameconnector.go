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
	if err := runConnector(ctx, cancel, cmd, "game-install", payload, track.observe); err != nil {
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
	send     func(DownloadProgress)
}

func (g *gameProgress) observe(e connectorEvent) {
	p := &g.p
	switch e.Stage {
	case "login", "resume-login":
		p.State = "connector"
	case "reconnect":
		p.State = "reconnect"
	case "plan":
		*p = DownloadProgress{State: "downloading", Total: e.Bytes}
	case "progress", "game-complete":
		p.State = "downloading"
		p.Done = e.Received + e.Reused
		if p.Total > 0 {
			p.Percent = min(100, 100*float64(p.Done)/float64(p.Total))
		}
		g.complete = e.Stage == "game-complete" && p.Total > 0 && p.Done >= p.Total
	case "licenses", "catalog", "transfer":
		p.State = "verifying"
	default:
		return
	}
	if g.send != nil {
		g.send(*p)
	}
}

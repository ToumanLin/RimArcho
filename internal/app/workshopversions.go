package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/source"
)

type WorkshopRevision struct {
	Manifest string
	Notes    string
	Updated  time.Time
	Current  bool
}

func appendRevision(rows []WorkshopRevision, e connectorEvent) ([]WorkshopRevision, bool, bool) {
	current := e.Stage == "history"
	if !current && (e.Stage != "revision" || len(rows) >= 200) {
		return rows, false, true
	}
	m := ""
	if e.Manifest != 0 && e.Manifest != ^uint64(0) {
		m = strconv.FormatUint(e.Manifest, 10)
	}
	if current {
		if m == "" {
			return rows, false, true
		}
		for i := range rows {
			if rows[i].Manifest == m && rows[i].Updated.Unix() == int64(e.Version) {
				rows[i].Current = true
				return rows, true, false
			}
		}
	}
	return append(rows, WorkshopRevision{Manifest: m, Notes: e.Notes, Updated: time.Unix(int64(e.Version), 0).UTC(), Current: current}), current, false
}

type revisionRunner func(context.Context, string, string, []string, string, uint64, func(connectorEvent)) error

// WorkshopVersions lists Steam's recent changes. An explicit manifest instead
// exports one verified copy outside the library, never updating a subscription.
func (a *App) WorkshopVersions(ref, manifest string) ([]WorkshopRevision, string, error) {
	ids, err := workshopIDs([]string{strings.TrimPrefix(ref, "ws:")})
	if err != nil {
		return nil, "", err
	}
	var gid uint64
	if manifest != "" {
		gid, err = strconv.ParseUint(manifest, 10, 64)
		if err != nil || gid == 0 || gid == ^uint64(0) || strconv.FormatUint(gid, 10) != manifest {
			return nil, "", errors.New("invalid Workshop manifest")
		}
	}
	ctx := context.Background()
	helper, err := a.playerConnector()
	if err != nil {
		return nil, "", err
	}
	op := "history"
	if gid != 0 {
		op = "snapshot"
	}
	return workshopVersionRequest(ctx, connectorRequest, helper, a.cacheDir("workshop-snapshots"), ids[0], gid, op)
}

func workshopVersionRequest(ctx context.Context, run revisionRunner, helper, base, id string, gid uint64, op string) ([]WorkshopRevision, string, error) {
	if err := os.MkdirAll(base, 0700); err != nil {
		return nil, "", err
	}
	if source.IsLink(base) {
		return nil, "", errors.New("Workshop snapshot cache must not be a link")
	}
	dir, err := os.MkdirTemp(base, ".revision-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)

	var rows []WorkshopRevision
	var details, ready, complete, bad bool
	err = run(ctx, helper, dir, []string{id}, op, gid, func(e connectorEvent) {
		if e.Stage == "login" {
			return
		}
		if complete || strconv.FormatUint(e.ID, 10) != id {
			bad = true
			return
		}
		if op == "history" {
			var invalid bool
			rows, complete, invalid = appendRevision(rows, e)
			bad = bad || invalid
			return
		}
		switch e.Stage {
		case "details":
			if op == "account-download" {
				gid = e.Manifest
			}
			bad = bad || details || gid == 0 || gid == ^uint64(0) || e.Manifest != gid
			details = true
		case "manifest":
			bad = bad || !details || ready
			ready = true
		case "progress":
			bad = bad || !ready
		case "complete":
			bad = bad || !ready
			complete = true
		default:
			bad = true
		}
	})
	if err != nil {
		if op == "account-download" {
			var failure *accountFailure
			if errors.As(err, &failure) {
				return nil, "", failure
			}
			return nil, "", errors.New("Workshop download unavailable: check the connection and item availability")
		}
		if op == "snapshot" {
			return nil, "", errors.New("Steam did not provide this snapshot. Check the item and manifest in workshop history")
		}
		return nil, "", fmt.Errorf("Workshop %s failed: %w", op, err)
	}
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	if bad || !complete {
		return nil, "", errors.New("Steam did not confirm this Workshop revision")
	}
	if op == "history" {
		return rows, "", nil
	}
	from := filepath.Join(dir, id)
	if source.IsLink(from) || source.AboutState(from) != source.AboutPresent {
		return nil, "", errors.New("snapshot is not a RimWorld Mod")
	}
	// Reserve a unique destination so even another simultaneous export is safe.
	parent, err := os.MkdirTemp(base, fmt.Sprintf("%s-%d-", id, gid))
	if err != nil {
		return nil, "", err
	}
	target := filepath.Join(parent, id)
	if err = os.Rename(from, target); err != nil {
		_ = os.Remove(parent)
		return nil, "", err
	}
	return nil, target, nil
}

// WorkshopAccountDownload requires a fresh Steam Guard approval in the helper.
// It neither falls back to anonymous nor records any account in the parent.
func (a *App) WorkshopAccountDownload(ref string) (string, error) {
	ids, err := workshopIDs([]string{strings.TrimPrefix(ref, "ws:")})
	if err != nil {
		return "", err
	}
	helper, err := a.playerConnector()
	if err != nil {
		return "", err
	}
	_, dest, err := workshopVersionRequest(context.Background(), connectorRequest, helper, a.cacheDir("workshop-snapshots"), ids[0], 0, "account-download")
	return dest, err
}

func (a *App) playerConnector() (string, error) {
	if !a.standaloneConnector(workshopAccount{account: "anonymous"}) {
		return "", errors.New("select the Steam Connector in a supported release with system network settings")
	}
	return a.connectorExe(context.Background())
}

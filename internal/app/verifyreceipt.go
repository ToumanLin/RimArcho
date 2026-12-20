package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// Unlike a download, repair may never infer a revision from a sibling,
// PublishedFileId.txt or Workshop history. Bind the original before provisioning.
func recordedCopyRevision(target string) (string, func() (uint64, error), error) {
	read := func() (versionOrigin, error) {
		if source.IsLink(target) || source.IsLink(filepath.Join(target, ".rimarcho")) || source.IsLink(filepath.Join(target, scan.OriginFile)) {
			return versionOrigin{}, fmt.Errorf("linked Workshop copy")
		}
		return backupOrigin(target)
	}
	o, err := read()
	if err != nil {
		return "", nil, err
	}
	if _, err := revisionNumber(o.WorkshopID); err != nil {
		return "", nil, fmt.Errorf("not a Workshop version backup")
	}
	pin, err := revisionNumber(o.WorkshopManifest)
	if err != nil {
		return "", nil, err
	}
	return o.WorkshopID, func() (uint64, error) {
		now, err := read()
		if err != nil || now != o {
			return 0, fmt.Errorf("backup identity changed")
		}
		return pin, nil
	}, nil
}

type repairReader struct {
	ctx context.Context
	r   io.Reader
}

func (r repairReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func confirmRepair(ctx context.Context, before connectorEvent, check func() error, inspect func() (verifyReceipt, error)) error {
	if err := check(); err != nil {
		return err
	}
	after, err := inspect()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	e := after.report
	if e.ID != before.ID || e.Manifest != before.Manifest || e.Files != before.Files || e.Bytes != before.Bytes ||
		e.Damaged != 0 || e.Reused != e.Bytes || len(after.changes) != 0 {
		return fmt.Errorf("Workshop files changed during repair; verify again")
	}
	return nil
}

// A successful process exit alone is not an item receipt: the helper also
// reports failures on stdout, including failures after the inspection.
type verifyReceipt struct {
	report  connectorEvent
	changes []connectorEvent
}

func (r *verifyReceipt) invalidDifference(e connectorEvent, pin uint64, staged int64) bool {
	return e.Manifest != pin || e.Bytes < 0 || e.Bytes > (8<<30)-staged ||
		len(r.changes) >= 100000 || e.Name == "" || (e.Kind != "modified" && e.Kind != "missing")
}

func (r *verifyReceipt) invalidReport(e connectorEvent, pin uint64, staged int64) bool {
	return e.Manifest != pin || e.Files <= 0 || e.Files < len(r.changes) ||
		e.Bytes <= 0 || e.Bytes > 8<<30 || e.Reused < 0 || e.Reused > e.Bytes ||
		e.Damaged != int64(len(r.changes)) || staged > e.Bytes || e.Bytes-e.Reused > staged
}

func pinnedReceipt(ctx context.Context, id string, pin uint64, inspect bool, run func(func(connectorEvent)) error) (verifyReceipt, error) {
	var r verifyReceipt
	item, err := revisionNumber(id)
	if err != nil || pin == 0 || pin == ^uint64(0) {
		return r, fmt.Errorf("invalid Workshop item or manifest")
	}
	if err := ctx.Err(); err != nil {
		return r, err
	}
	var details, verified, complete, invalid bool
	var staged int64
	err = run(func(e connectorEvent) {
		if invalid || e.Stage == "login" || e.Stage == "search" {
			return
		}
		if e.ID != item || complete || e.Manifest != 0 && e.Manifest != pin {
			invalid = true
			return
		}
		switch e.Stage {
		case "details":
			invalid = details || e.Manifest != pin
			details = true
		case "manifest":
			invalid = !details || verified
		case "difference":
			invalid = !details || verified || r.invalidDifference(e, pin, staged)
			if !invalid {
				staged += e.Bytes
				r.changes = append(r.changes, e)
			}
		case "verified":
			invalid = !details || verified || r.invalidReport(e, pin, staged)
			r.report, verified = e, true
			if !invalid && !inspect && e.Damaged > 0 {
				verifyStage(ctx, "fetch")
			}
		case "progress", "complete":
			invalid = !verified || inspect || len(r.changes) == 0
			if e.Stage == "complete" {
				invalid = invalid || e.Manifest != pin || e.Bytes != staged
				complete = true
			}
		default:
			invalid = true
		}
	})
	if ctx.Err() != nil {
		return verifyReceipt{}, ctx.Err()
	}
	if err != nil {
		return verifyReceipt{}, err
	}
	if invalid || !verified || !inspect && len(r.changes) != 0 && !complete {
		return verifyReceipt{}, fmt.Errorf("incomplete verification of Workshop %s manifest %d; no upgrade attempted", id, pin)
	}
	return r, nil
}

func verifyPinned(ctx context.Context, exe, dir, target, id string, pin uint64, inspect bool) (verifyReceipt, error) {
	return pinnedReceipt(ctx, id, pin, inspect, func(emit func(connectorEvent)) error {
		return connectorWithSource(ctx, exe, dir, []string{id}, "verify", pin, "", "", target, inspect, emit)
	})
}

// A replacement directory can have identical metadata. Keep the original
// directory identity as well as re-reading the copy's manifest.
func verificationGuard(ctx context.Context, target string, check func() error) (func() error, error) {
	// Windows Lstat defers identity lookup until the first SameFile.
	// Capture it before the helper starts, not after it returns.
	before, err := revisionFolderInfo(target)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() || source.IsLink(target) {
		return nil, fmt.Errorf("linked Workshop directory")
	}
	return func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		now, err := revisionFolderInfo(target)
		if err != nil || !os.SameFile(before, now) || source.IsLink(target) {
			return fmt.Errorf("Workshop directory changed")
		}
		return check()
	}, nil
}

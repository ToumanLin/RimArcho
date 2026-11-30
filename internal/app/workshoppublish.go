package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// WorkshopPublish is the maintainer's Archo Monitor upload (17 §5.1); a player's Mod goes
// through PublishMod.
func (a *App) WorkshopPublish(ctx context.Context, request steamworks.PublishRequest, progress func(string)) (id uint64, legal bool, err error) {
	return a.workshopPublish(ctx, request, progress, &publishRun{})
}

// publishRun is what PublishMod needs to know of a run beside its result.
type publishRun struct {
	created   func(id uint64) error // called as soon as Steam created the item
	published bool                  // the main update is on Steam (a translation can still fail)
	uncertain bool                  // it ended without a result or a definite error
}

// workshopPublish runs one upload, independent of Mod subscriptions. It reuses the
// subscription worker's runtime and never starts the game.
func (a *App) workshopPublish(ctx context.Context, request steamworks.PublishRequest, progress func(string), run *publishRun) (id uint64, legal bool, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, stop := context.WithTimeout(ctx, 31*time.Minute)
	defer stop()
	dir, err := a.SteamRuntime()
	if err != nil {
		return 0, false, err
	}
	f, err := os.CreateTemp(filepath.Dir(request.Content), ".workshop-publish-*.json")
	if err != nil {
		return 0, false, err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false) // <, > and & would take six bytes each of the request's limit
	writeErr := enc.Encode(request)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return 0, false, err
	}
	id = request.ID
	var workerError string
	var createdErr error
	done := false
	last := ""
	consume := func(line string) {
		switch {
		case strings.HasPrefix(line, "ERROR "):
			workerError = strings.TrimPrefix(line, "ERROR ")
		case strings.HasPrefix(line, "CREATED "), strings.HasPrefix(line, "PUBLISHED "):
			var kind string
			var got uint64
			var flag int
			if n, _ := fmt.Sscanf(line, "%s %d %d", &kind, &got, &flag); n == 3 && got != 0 {
				id, legal = got, legal || flag != 0
				run.published = run.published || kind == "PUBLISHED"
				if kind == "CREATED" && run.created != nil {
					createdErr = run.created(id)
				}
				if progress != nil && kind == "CREATED" {
					progress(fmt.Sprintf("progress: created ws:%d", id))
				}
			}
		case strings.HasPrefix(line, "TRANSLATED "):
			if f := strings.Fields(line); progress != nil && len(f) == 3 {
				progress("progress: set the " + f[2] + " title and description")
			}
		case strings.HasPrefix(line, "LEGAL "):
			if progress != nil {
				progress(strings.TrimPrefix(line, "LEGAL "))
			}
		case strings.HasPrefix(line, "UPLOAD "):
			var status uint32
			var got, total uint64
			if n, _ := fmt.Sscanf(line, "UPLOAD %d %d %d", &status, &got, &total); n != 3 {
				return
			}
			state := map[uint32]string{0: "waiting", 1: "preparing configuration", 2: "preparing content", 3: "uploading content", 4: "uploading preview", 5: "committing changes"}[status]
			text := "progress: Workshop " + state
			if total > 0 {
				text += fmt.Sprintf(" %d%% (%d / %d bytes)", min(uint64(float64(got)*100/float64(total)), 100), got, total)
			}
			key := fmt.Sprintf("%d/%d", status, uint64(float64(got)*10/float64(max(total, 1))))
			if progress != nil && key != last {
				progress(text)
				last = key
			}
		case line == steamworks.DoneLine(steamworks.Publish, 1):
			done = true
		}
	}
	args := []string{steamworks.Publish, f.Name()}
	switch {
	case a.SteamWorkerStream != nil:
		err = a.SteamWorkerStream(ctx, dir, args, consume)
	case a.SteamWorker != nil:
		var out string
		out, err = a.SteamWorker(dir, args)
		for _, line := range strings.Split(out, "\n") {
			consume(strings.TrimSpace(line))
		}
	default:
		err = steamWorkerStreaming(ctx, dir, args, consume)
	}
	run.uncertain = err != nil
	if workerError != "" {
		err = errors.New(workerError)
		run.uncertain = strings.Contains(workerError, "timed out") || strings.Contains(workerError, "call result") || strings.Contains(workerError, "while communicating")
	}
	if ctx.Err() != nil {
		run.uncertain = true
		err = fmt.Errorf("Workshop publish interrupted: %w; check the item page before retrying", ctx.Err())
	}
	if err == nil && (!run.published || !done) {
		run.uncertain = true
		err = errors.New("Steam worker exited without confirming publication; check the item page before retrying")
	}
	err = withItemPage(err, id, legal)
	if createdErr != nil && progress != nil {
		progress(fmt.Sprintf("warning: item %d could not be recorded: %v", id, createdErr))
	}
	return id, legal, err
}

// withItemPage adds the item, and what is left to do on its page, to a failed upload.
func withItemPage(err error, id uint64, legal bool) error {
	if err == nil || id == 0 {
		return err
	}
	err = fmt.Errorf("%w; item: https://steamcommunity.com/sharedfiles/filedetails/?id=%d", err, id)
	if legal {
		err = fmt.Errorf("%w; accept the Steam Workshop legal agreement on that page; the item stays hidden until accepted", err)
	}
	return err
}

package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// After a resubscribe's download stalls (11 §2.3): ask the public Workshop API once, in one
// request for every item that stalled together, and read Steam's own Workshop log. The
// public answer 9 does not stop Steam from delivering (research 2026-12-03), so nothing is
// refused beforehand; it only names the reason once the download has failed.

const (
	stallRemoved = workshopMissing // the fact first: the reason column cuts long text
	stallDenied  = "access denied by Steam: the author may have removed it from the Workshop or made it private"
	stallRecycle = "the previous copy is in the recycle bin"
)

// stallReasons gives each stalled item its reason: removed when the public API answers 9,
// access denied when Steam's log says so for a download asked for since since, otherwise
// the stall text unchanged. recycled names the items whose previous folder went to the
// recycle bin; their known reasons say so. A failed request leaves the items unknown.
func (a *App) stallReasons(ctx context.Context, ids []string, recycled map[string]bool, since time.Time) map[string]string {
	details := a.preflightWorkshop(ctx, ids)
	denied := a.steamDownloadDenied(ids, since)
	why := map[string]string{}
	for _, id := range ids {
		text := ""
		switch {
		case details[id].Result == 9:
			text = stallRemoved
		case denied[id]:
			text = stallDenied
		default:
			why[id] = downloadFailure("failed:download-stalled").Error()
			continue
		}
		if recycled[id] {
			text += "; " + stallRecycle
		}
		why[id] = text
	}
	return why
}

// workshopLogResult is a line of Steam's logs/workshop_log.txt, with or without the date:
// "[2026-12-03 03:15:34] Download item 3114183220 result : Access Denied".
var workshopLogResult = regexp.MustCompile(`^\[?(?:(\d{4}-\d{2}-\d{2}) )?(\d{2}:\d{2}:\d{2})\]?\s+Download item (\d+) result : (.+?)\s*$`)

// steamDownloadDenied reads the end of Steam's Workshop log for "Access Denied" answers to
// the downloads of ids requested since since. Without the log nothing is known.
func (a *App) steamDownloadDenied(ids []string, since time.Time) map[string]bool {
	roots := a.SteamClientRoots
	if roots == nil {
		roots = env.SteamClientRoots
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	denied := map[string]bool{}
	for _, root := range roots() {
		if root == "" {
			continue
		}
		b := readTail(filepath.Join(root, "logs", "workshop_log.txt"), 512<<10)
		if b == nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			m := workshopLogResult.FindStringSubmatch(strings.TrimRight(line, "\r"))
			if m == nil || !want[m[3]] {
				continue
			}
			at, ok := logTime(m[1], m[2], since)
			if !ok || at.Before(since.Add(-2*time.Second)) {
				continue
			}
			// the last answer counts: a later OK clears an earlier refusal
			denied[m[3]] = strings.EqualFold(m[4], "Access Denied")
		}
		return denied
	}
	return denied
}

// logTime reads a log line's local time; a line without a date is from since's day, or the
// day after when that puts it before since by more than 12 hours.
func logTime(date, clock string, since time.Time) (time.Time, bool) {
	dated := date != ""
	if !dated {
		date = since.Format("2006-01-02")
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", date+" "+clock, since.Location())
	if err != nil {
		return time.Time{}, false
	}
	if !dated && t.Before(since.Add(-12*time.Hour)) {
		t = t.AddDate(0, 0, 1)
	}
	return t, true
}

// readTail is at most the last n bytes of path, or nil.
func readTail(path string, n int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	if fi.Size() > n {
		if _, err := f.Seek(fi.Size()-n, io.SeekStart); err != nil {
			return nil
		}
	}
	b, err := io.ReadAll(io.LimitReader(f, n))
	if err != nil {
		return nil
	}
	return b
}

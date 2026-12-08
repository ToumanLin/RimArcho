package app

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// After a resubscribe's download stalls (11 §2.3): ask the public Workshop API once, in one
// request for every item that stalled together, and read Steam's own Workshop log. The
// public answer 9 does not stop Steam from delivering (2026-12-03 VM probe, GitHub #44: six
// removed items subscribed and installed in 4–6 s; two others got Access Denied (15) at
// download time, logged by Steam within 1 s), so nothing is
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

// workshopLogResult is a line of Steam's logs/workshop_log.txt:
// "[2026-12-01 01:55:11] [AppID 294100] Download item 3114183220 result : Access Denied".
var workshopLogResult = regexp.MustCompile(`^\[(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})\]\s+(?:\[AppID \d+\]\s+)?Download item (\d+) result : (.+?)\s*$`)

// steamDownloadDenied reads Steam's Workshop logs for "Access Denied" answers to the
// downloads of ids since since: every Steam client folder's workshop_log.txt (a stale
// install's log may sit beside the one in use) and, when Steam rotated it since since, its
// workshop_log.previous.txt. The latest answer for an item counts. No log, nothing known.
func (a *App) steamDownloadDenied(ids []string, since time.Time) map[string]bool {
	roots := a.SteamClientRoots
	if roots == nil {
		roots = env.SteamClientRoots
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	type answer struct {
		at     time.Time
		denied bool
	}
	last := map[string]answer{}
	from := since.Add(-2 * time.Second)
	for _, root := range roots() {
		if root == "" {
			continue
		}
		dir := filepath.Join(root, "logs")
		for _, name := range []string{"workshop_log.previous.txt", "workshop_log.txt"} {
			path := filepath.Join(dir, name)
			fi, err := os.Stat(path)
			if err != nil || fi.ModTime().Before(from) {
				continue // nothing written since the watch began
			}
			for _, m := range workshopLogResults(path, fi) {
				if !want[m[2]] {
					continue
				}
				at, err := time.ParseInLocation("2006-01-02 15:04:05", m[1], since.Location())
				if err != nil || at.Before(from) || at.Before(last[m[2]].at) {
					continue
				}
				last[m[2]] = answer{at, strings.EqualFold(m[3], "Access Denied")}
			}
		}
	}
	denied := map[string]bool{}
	for id, ans := range last {
		denied[id] = ans.denied
	}
	return denied
}

// workshopLogCache keeps the result lines of each Steam Workshop log as last read, by size
// and time: a preview of a selection runs one dry run per copy, and each would otherwise
// read up to 512 KB of the log again.
var workshopLogCache struct {
	sync.Mutex
	m map[string]workshopLogRead
}

type workshopLogRead struct {
	size    int64
	mod     time.Time
	results [][]string // workshopLogResult's submatches
}

// workshopLogResults is the "Download item" result lines in the last 512 KB of the log path.
func workshopLogResults(path string, fi os.FileInfo) [][]string {
	c := &workshopLogCache
	c.Lock()
	r, ok := c.m[path]
	c.Unlock()
	if ok && r.size == fi.Size() && r.mod.Equal(fi.ModTime()) {
		return r.results
	}
	r = workshopLogRead{size: fi.Size(), mod: fi.ModTime()}
	for _, line := range strings.Split(string(readTail(path, 512<<10)), "\n") {
		if m := workshopLogResult.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
			r.results = append(r.results, m)
		}
	}
	c.Lock()
	if c.m == nil || len(c.m) > 16 {
		c.m = map[string]workshopLogRead{}
	}
	c.m[path] = r
	c.Unlock()
	return r.results
}

// readTail is the whole lines in the last n bytes of path, or nil.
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
	cut := fi.Size() > n
	if cut {
		if _, err := f.Seek(fi.Size()-n, io.SeekStart); err != nil {
			return nil
		}
	}
	b, err := io.ReadAll(io.LimitReader(f, n))
	if err != nil {
		return nil
	}
	if cut {
		// the first line is a fragment
		if k := bytes.IndexByte(b, '\n'); k >= 0 {
			b = b[k+1:]
		} else {
			b = nil
		}
	}
	return b
}

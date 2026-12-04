package app_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// Only a folder RimArcho moved to the recycle bin is said to be there: one Steam deleted
// after the unsubscribe is gone.
func TestResubscribeStallBinNoteOnlyWhenRecycled(t *testing.T) {
	t.Parallel()
	e, _, why := stallFixture(t, map[string]int{"8101": 9, "8201": 9}, nil)
	op, err := e.App.Workshop(steamworks.Resubscribe, []string{"ws:8201"}, true)
	if err != nil {
		t.Fatal(err)
	}
	gone := op.Items[0].Folder
	var calls [][]string
	steam := fakeSteamWorker(&calls)
	e.App.SteamWorker = func(dir string, args []string) (string, error) {
		if args[0] == steamworks.Unsubscribe {
			os.RemoveAll(gone) // Steam deletes it before RimArcho gets to it
		}
		return steam(dir, args)
	}
	op = resubscribeStalled(t, e, why)
	for i, it := range op.Items[:2] {
		want := removedText + binNote
		if it.WorkshopID == "8201" {
			want = removedText
		}
		if it.Result != want || why[i] != want {
			t.Errorf("%s: %q %q; want %q", it.WorkshopID, it.Result, why[i], want)
		}
	}
}

// Every Steam folder's log is read, not only the first: a stale install's log beside the
// one in use, not written since the watch began, is passed over. A refusal in the log Steam
// rotated to workshop_log.previous.txt during the watch counts.
func TestResubscribeStallReadsEveryAndRotatedLog(t *testing.T) {
	t.Parallel()
	now := time.Now()
	e, _, why := stallFixtureLogs(t, map[string]int{"8101": 1, "8201": 1, "8301": 1, "8401": 1}, map[string]logAt{
		"workshop_log.previous.txt": func(at time.Time) string { return wsLog(at, "Download item 8101 result : Access Denied") + "\r\n" },
		"workshop_log.txt":          func(at time.Time) string { return wsLog(at, "Download item 8201 result : Access Denied") + "\r\n" },
	})
	stale := filepath.Join(t.TempDir(), "OldSteam")
	log := filepath.Join(stale, "logs", "workshop_log.txt")
	e.WriteFile(log, wsLog(now, "Download item 8301 result : Access Denied")+"\n")
	old := time.Now().Add(-40 * 24 * time.Hour) // older than the look-back before a resubscribe too
	if err := os.Chtimes(log, old, old); err != nil {
		t.Fatal(err)
	}
	live := e.App.SteamClientRoots()[0]
	e.App.SteamClientRoots = func() []string { return []string{stale, live} }
	op := resubscribeStalled(t, e, why)
	want := map[string]string{"8101": deniedText + binNote, "8201": deniedText + binNote, "8301": stallText, "8401": stallText}
	for i, it := range op.Items {
		if it.Result != want[it.WorkshopID] || why[i] != want[it.WorkshopID] {
			t.Errorf("%s: %q %q; want %q", it.WorkshopID, it.Result, why[i], want[it.WorkshopID])
		}
	}
}

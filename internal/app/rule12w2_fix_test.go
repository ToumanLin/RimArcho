package app_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// 12 §4.4 "Load it anyway": a Mod of the save whose subscription failed for good (the item
// is gone from the Workshop) is not waited for: launch starts the game and says the save
// loads without it.
func TestRule12FailedSubscriptionNotWaitedFor(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	steamDLL(e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.App.HTTP = &http.Client{Transport: preflightTransport(func(*http.Request) (*http.Response, error) {
		body := `{"response":{"publishedfiledetails":[{"publishedfileid":"99","result":9}]}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	e.App.SteamWorker = func(string, []string) (string, error) {
		t.Error("an item gone from the Workshop was sent to Steam")
		return "", nil
	}
	out, code := e.Run("saves", "fix", "Tundra 2", "--launch")
	if code != 0 || len(e.Launched) != 1 || !strings.Contains(out, "without: 1 Mod of the save that cannot be downloaded") ||
		!strings.Contains(out, "ws:99") || strings.Contains(out, "not started") {
		t.Fatalf("launched %v, exit %d:\n%s", e.Launched, code, out)
	}
}

package subscribe_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// 11 §1 rule 4: a subscription's origin lives in the Mod's .rimarcho/source.json under the
// field names kind, url, repo, workshop_id, ref_type, ref, installed, latest, checked_at,
// check_error and previous, so files written by any RimArcho version keep reading back.
func TestRule11SourceRecordFieldNames(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	r := &subscribe.Record{Kind: "git", URL: "https://example.invalid/a", Repo: "https://example.invalid/a.git", WorkshopID: "8100",
		RefType: "branch", Ref: "main", Installed: "a", InstalledAt: now, Latest: "b", CheckedAt: now, CheckError: "offline",
		Previous: "z", PreviousAt: now}
	if err := subscribe.Write(dir, r); err != nil {
		t.Fatal(err)
	}
	if subscribe.File != ".rimarcho/source.json" {
		t.Fatalf("the record is %s", subscribe.File)
	}
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(".rimarcho/source.json")))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"kind", "url", "repo", "workshop_id", "ref_type", "ref", "installed", "latest", "checked_at", "check_error", "previous"} {
		if _, ok := fields[k]; !ok {
			t.Errorf("source.json lacks %q:\n%s", k, b)
		}
	}
}

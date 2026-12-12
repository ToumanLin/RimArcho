package feedback

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestSteamCMDRecordWire: the record RimArcho sends is the one the collector's test accepts
// (feedback-relay/testdata/steamcmd-record.json, read by steamcmd-research.test.mjs): same
// fields, same bands, nothing more.
func TestSteamCMDRecordWire(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "feedback-relay", "testdata", "steamcmd-record.json"))
	if err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var r SteamCMDRecord
	if err := d.Decode(&r); err != nil {
		t.Fatal(err)
	}
	if !r.Valid() {
		t.Fatalf("fixture is not valid: %+v", r)
	}
	b, _ := json.Marshal(r)
	if !bytes.Equal(b, bytes.TrimSpace(raw)) {
		t.Fatalf("wire form\n%s\nfixture\n%s", b, raw)
	}
	for _, bad := range []func(*SteamCMDRecord){
		func(r *SteamCMDRecord) { r.Pop = "203.0.113.7" },
		func(r *SteamCMDRecord) { r.CDN, r.Pop = "china", "hkg1" },
		func(r *SteamCMDRecord) { r.End = "Timeout downloading item 8100" },
		func(r *SteamCMDRecord) { r.Attempt = 4 },
		func(r *SteamCMDRecord) { r.LanguageGroup = "zh-CN" },
	} {
		c := r
		bad(&c)
		if c.Valid() {
			t.Fatalf("valid: %+v", c)
		}
	}
}

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// A known-bad.json saved with a UTF-8 byte order mark (Notepad, PowerShell 5's Out-File) is
// read like one without; one that cannot be parsed says so instead of matching nothing in
// silence (05 §5.7 "Known-bad list").
func TestKnownBadListBOMAndParseError(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	a := &App{Home: home}
	m := &store.Mod{DeclaredWorkshop: "123456"}
	p := filepath.Join(home, KnownBadFile)
	if a.KnownBadError() != nil || a.knownBad().match(m, nil) != nil {
		t.Fatal("no file: no error, no match")
	}
	doc := `{"entries":[{"workshop":"123456","reason":"steals logins"}]}`
	write := func(b string, at time.Time) {
		if err := os.WriteFile(p, []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, at, at) // the list is reread when its stamp changes
	}
	now := time.Now()
	write("\xef\xbb\xbf"+doc, now)
	if err := a.KnownBadError(); err != nil {
		t.Fatalf("with a BOM: %v", err)
	}
	if e := a.knownBad().match(m, nil); e == nil || e.Reason != "steals logins" {
		t.Fatalf("with a BOM the entry is not matched: %+v", e)
	}
	write(`{"entries":[{"workshop":"123456",}]}`, now.Add(time.Second))
	err := a.KnownBadError()
	if err == nil || !strings.Contains(err.Error(), KnownBadFile) {
		t.Fatalf("a broken list: %v", err)
	}
	if a.knownBad().match(m, nil) != nil {
		t.Fatal("a broken list matched")
	}
	write(doc, now.Add(2*time.Second))
	if a.KnownBadError() != nil || a.knownBad().match(m, nil) == nil {
		t.Fatal("the fixed list is not read again")
	}
}

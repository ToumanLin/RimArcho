package modsec

import (
	"bytes"
	"flag"
	"os"
	"strings"
	"testing"
)

var updateStrings = flag.Bool("update", false, "write strings.dat from strings.txt")

// strings.dat is strings.txt encoded; -update writes it.
func TestStringsDat(t *testing.T) {
	text, err := os.ReadFile("strings.txt")
	if err != nil {
		t.Fatal(err)
	}
	text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
	want := encodeStrings(text)
	if *updateStrings {
		if err := os.WriteFile("strings.dat", want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !bytes.Equal(stringsDat, want) {
		t.Fatal("strings.dat differs from strings.txt: go test ./internal/modsec -run TestStringsDat -update")
	}
	// the encoded file carries none of the text
	for _, l := range []string{"wallet.dat", "loginusers.vdf", "add-mppreference", "writeprocessmemory", "api.telegram.org", "bitsadmin", "frombase64string", "confusedby"} {
		if bytes.Contains(bytes.ToLower(stringsDat), []byte(l)) {
			t.Fatalf("strings.dat carries %q", l)
		}
	}
	if len(strRules) < 50 || len(nativeRules) < 20 || len(reflected) < 20 || len(patterns) != 2 || len(obfuscatorMarkers) != 14 {
		t.Fatalf("tables %d %d %d %d %d", len(strRules), len(nativeRules), len(reflected), len(patterns), len(obfuscatorMarkers))
	}
	for _, r := range strRules {
		if r.name != strings.ToLower(r.name) {
			t.Fatalf("str rule %q is not lower case", r.name)
		}
	}
}

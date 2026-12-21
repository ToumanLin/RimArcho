package scan

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/vdf"
)

const restoreFixture = "\ufeff// {\r\n" + `"AppWorkshop" { "appid" "294100" "other" { "note" "\"{" }` + "\r\n" + ` "WorkshopItemDetails" { "12" { "manifest" "99" } "2" { "manifest" "88" } }` + "\r\n" + ` "WorkshopItemsInstalled" {` + "\r\n\t" + `} "tail" "keep" }`

func TestRestoreInstalled(t *testing.T) {
	raw := []byte(restoreFixture)
	entries := map[string]ACFItem{"12": {Manifest: "99", Size: 7, TimeUpdated: 8}, "2": {Manifest: "88", Size: 3, TimeUpdated: 4}}
	out, err := RestoreInstalled(raw, entries)
	if err != nil {
		t.Fatal(err)
	}
	prefix, suffix, _ := strings.Cut(restoreFixture, "{\r\n\t}")
	s := string(out)
	if string(raw) != restoreFixture || !strings.HasPrefix(s, prefix+"{") || !strings.HasSuffix(s, "\r\n\t}"+suffix) || strings.Contains(strings.ReplaceAll(s, "\r\n", ""), "\n") {
		t.Fatal(s)
	}
	doc, err := vdf.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	n := doc.Get("AppWorkshop").Get("WorkshopItemsInstalled")
	if len(kids(n)) != 2 || n.Str("12", "manifest") != "99" || n.Str("12", "size") != "7" || n.Str("12", "timeupdated") != "8" || n.Str("2", "manifest") != "88" {
		t.Fatal(s)
	}
	if _, err := RestoreInstalled(out, entries); err == nil {
		t.Fatal("accepted populated object")
	}
}

func TestRestoreInstalledRejects(t *testing.T) {
	good := ACFItem{Manifest: "99", Size: 7, TimeUpdated: 8}
	reject := func(raw string, entries map[string]ACFItem) {
		t.Helper()
		if out, err := RestoreInstalled([]byte(raw), entries); err == nil || out != nil {
			t.Fatalf("accepted %q %+v", raw, entries)
		}
	}
	for old, replacement := range map[string]string{"294100": "1", "appid": "missing", "99": "100", "12": "13", "\"tail\"": "\"APPID\"", "\"manifest\"": "\"Manifest\" \"99\" \"manifest\"", "{\r\n\t}": "\"\"", "keep\" }": "keep\"", "other": "WorkshopItemsInstalled"} {
		reject(strings.Replace(restoreFixture, old, replacement, 1), map[string]ACFItem{"12": good})
	}
	reject(restoreFixture, nil)
	reject(restoreFixture, map[string]ACFItem{"12": good, "3": good})
	for _, bad := range []ACFItem{{Manifest: "99", Size: -1, TimeUpdated: 1}, {Manifest: "99", Size: 1}, {Manifest: "", Size: 1, TimeUpdated: 1}} {
		reject(restoreFixture, map[string]ACFItem{"12": bad})
	}
}

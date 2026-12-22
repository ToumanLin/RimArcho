package scan

import (
	"strings"
	"testing"
)

const seedOld = `"7" { "manifest" "33" "extra" "keep" }`

// Seeding adds only new installations, preserving subscriptions and every original byte.
func TestSeedInstalled(t *testing.T) {
	for _, nl := range []string{"\r\n", "\n"} {
		prefix, suffix, _ := strings.Cut(strings.ReplaceAll(restoreFixture, "\r\n", nl), nl+"\t}")
		suffix = nl + seedOld + nl + "\t}" + suffix
		raw := []byte(prefix + suffix)
		item := ACFItem{Manifest: "45", Size: 6, TimeUpdated: 9, Subscribed: true}
		out, err := SeedInstalled(raw, map[string]ACFItem{"8": item, "4": item})
		if err != nil {
			t.Fatal(err)
		}
		s := string(out)
		if string(raw) != prefix+suffix || !strings.HasPrefix(s, prefix) || !strings.HasSuffix(s, suffix) ||
			strings.Index(s, `"4"`) > strings.Index(s, `"8"`) || strings.ContainsAny(strings.ReplaceAll(s, nl, ""), "\r\n") {
			t.Fatal(s)
		}
		a, err := ParseACF("", out)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"4", "8"} {
			if it := a.Items[id]; it == nil || !it.Installed || it.Subscribed || it.Manifest != "45" || it.Size != 6 || it.TimeUpdated != 9 {
				t.Fatal(s)
			}
		}
	}
}

// Seeding rejects the entire batch on conflicts, pending work or ambiguous input.
func TestSeedInstalledRejects(t *testing.T) {
	raw := strings.Replace(restoreFixture, "{\r\n\t}", "{"+seedOld+"}", 1)
	good := ACFItem{Manifest: "99", Size: 7, TimeUpdated: 8}
	reject := func(s string, entries map[string]ACFItem) {
		t.Helper()
		if out, err := SeedInstalled([]byte(s), entries); err == nil || out != nil {
			t.Fatalf("accepted %q %+v", s, entries)
		}
	}
	for _, id := range []string{"7", "12", "2", "01", "0", "x"} {
		reject(raw, map[string]ACFItem{"4": good, id: good})
	}
	reject(raw, nil)
	for _, item := range []ACFItem{{Manifest: "0", Size: 1, TimeUpdated: 1}, {Manifest: "1", Size: 1}, {Manifest: "1", TimeUpdated: 1}} {
		reject(raw, map[string]ACFItem{"4": item})
	}
	for _, s := range []string{restoreFixture, raw + "\x00", strings.Replace(raw, "294100", "1", 1),
		strings.Replace(raw, "WorkshopItemDetails", "missing", 1), strings.Replace(raw, "tail", "APPID", 1),
		strings.Replace(raw, seedOld, seedOld+" "+seedOld, 1),
		strings.Replace(raw, "tail", "NeedsDownload", 1), strings.Replace(raw, `"tail" "keep"`, `"NeedsUpdate" "1"`, 1)} {
		reject(s, map[string]ACFItem{"4": good})
	}
}

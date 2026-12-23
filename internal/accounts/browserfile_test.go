package accounts

import "testing"

// TestRule11BrowserFileBoundary: the child starts on a public file page,
// never a signed action, login endpoint or third-party origin (11 §4).
func TestRule11BrowserFileBoundary(t *testing.T) {
	for raw, want := range map[string]bool{
		Site + "files/file/51965-hotels-and-recreation/":   true,
		Site + "files/file/42/?do=download":                false,
		Site + "files/file/42/../../login/":                false,
		"https://www.loverslab.com.example/files/file/42/": false,
		"https://a@www.loverslab.com/files/file/42/":       false,
	} {
		if validBrowserPage(raw) != want {
			t.Fatal(raw)
		}
	}
	if sameFilePage(Site+"files/file/12/", Site+"files/file/123/") {
		t.Fatal("wrong file")
	}
	if !externalFileURL("https://example.org/test.zip") || externalFileURL(Site+"login/") || externalFileURL("file:///test") {
		t.Fatal("wrong handoff")
	}
}

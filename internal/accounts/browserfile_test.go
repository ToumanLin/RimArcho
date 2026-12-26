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

// TestRule11DownloadPopup: only an explicit download for the active item
// stays in WebView2. External destinations stay separate (11 §4, #108).
func TestRule11DownloadPopup(t *testing.T) {
	page := Site + "files/file/42-example/"
	for raw, want := range map[string]string{
		page + "?do=download&r=1":                                 "navigate",
		page + "?do=download&do=delete":                           "",
		page + "?do=delete":                                       "",
		Site + "files/file/421/?do=download":                      "",
		Site + "login/":                                           "",
		"javascript:alert(1)":                                     "",
		"https://gitgud.io/a/b/-/archive/main/b.zip":              "gitgud https://gitgud.io/a/b/-/archive/main/b.zip",
		"https://gitgud.io/a/b/-/archive/main/b.zip?token=secret": "",
	} {
		if got := filePopup(page, page+"?do=download", raw, true); got != want {
			t.Errorf("%s: %q", raw, got)
		}
		if filePopup(page, page, raw, false) != "" || filePopup(page, Site+"login/", raw, true) != "" {
			t.Fatal("popup without user or current item")
		}
	}
}

package netcfg

import (
	"net/http"
	"testing"
)

// TestRule17DirectBlocks: 17 §2.2. A configured proxy disables anonymous
// cache delivery. Neither the redirect target nor a proxy gets a scoped URL.
func TestRule17DirectBlocks(t *testing.T) {
	t.Cleanup(func() { Configure(Settings{}) })
	req, err := http.NewRequest("GET", "http://cache.example.invalid/chunk?fixture", nil)
	if err != nil {
		t.Fatal(err)
	}
	c := PublicSteamBlocks()
	if c.CheckRedirect(req, nil) != http.ErrUseLastResponse || c.Jar != nil {
		t.Fatal("cache followed redirects or enabled cookies")
	}
	Configure(Settings{Proxy: "http://127.0.0.1:1234"})
	if p, e := directSteamBlock(req); e == nil || p != nil {
		t.Fatal("allowed proxy")
	}
	Configure(Settings{Proxy: "off"})
	if p, e := directSteamBlock(req); e != nil || p != nil {
		t.Fatal("blocked direct")
	}
}

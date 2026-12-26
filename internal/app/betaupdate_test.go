package app

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

// TestRule17NetworkBetaAssets: automatic installation requires both the archive
// and its digest at the official GitHub release for this exact version (17 §5.1).
func TestRule17NetworkBetaAssets(t *testing.T) {
	const version = "1.3.4-network.1"
	const prefix = "https://github.com/ToumanLin/RimArcho/releases/download/v" + version + "/"
	name := selfupdate.ArchiveName(version, "windows", "amd64")
	r := selfupdate.Release{Version: version, Zip: selfupdate.Asset{Name: name, URL: prefix + name}, Sum: selfupdate.Asset{Name: name + ".sha256", URL: prefix + name + ".sha256"}}
	if !officialBetaAssets(&r) {
		t.Fatal("rejected matching GitHub release")
	}
	for _, asset := range []*selfupdate.Asset{&r.Zip, &r.Sum} {
		original := asset.URL
		for _, bad := range []string{"https://example.org/" + asset.Name, prefix + "other/" + asset.Name, "http://github.com/ToumanLin/RimArcho/releases/download/v" + version + "/" + asset.Name} {
			asset.URL = bad
			if officialBetaAssets(&r) {
				t.Fatal(bad)
			}
		}
		asset.URL = original
	}
}

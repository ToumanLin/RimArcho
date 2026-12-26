package selfupdate

import "testing"

func TestNetworkBetaVersions(t *testing.T) {
	for v, want := range map[string]string{"1.3.4-network.1": "1.3.3", "v1.4.1-network.23": "1.4.0", "1.4.0-network.1": "", "1.3.4-network.0": "", "1.3.4-network.01": "", "1.3.4-beta.1": "", "1.3.4-network.1+secret": "", "1.3.4": ""} {
		if NetworkBase(v) != want {
			t.Fatal(v)
		}
	}
	if (&Client{}).channelRelease(githubRelease{Tag: "v1.3.4-network.1", Prerelease: true}) {
		t.Fatal("unrelated prerelease channel")
	}
}

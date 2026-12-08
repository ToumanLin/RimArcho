package textures

import "runtime"

// Upstream publishes no macOS todds. scripts/todds-mac/build.sh builds 0.4.1 for Apple
// silicon (static libraries, macOS 13 and newer, no regular expressions); the zip it made
// is pinned here like the upstream releases (17 §2.2) and would be published as an asset
// of RimArcho's own GitHub release "todds-0.4.1", a prerelease, so RimArcho's update check
// never takes it for a RimArcho release. Until that asset is published (ToddsMacHosted),
// RimArcho offers no download and says how to provide todds instead.
const (
	ToddsExecutable = "todds"
	ToddsZipURL     = "https://github.com/ToumanLin/RimArcho/releases/download/todds-0.4.1/todds_macOS_arm64_0.4.1.zip"
	ToddsZipSize    = 1824074
	ToddsZipSHA256  = "8121e0c6ae2dec7dc778496ca0a3e3150cb815ed84fcc9b3912c3e7a099c1d6d"
	ToddsMissing    = "Texture optimisation needs todds 0.4.1, which has no macOS release of its own yet. Build it for Apple silicon with scripts/todds-mac/build.sh from RimArcho's source (https://github.com/ToumanLin/RimArcho), then put todds on PATH or set textures.todds to its full path."
)

// ToddsMacHosted says the pinned zip is published at ToddsZipURL. The maintainer sets it
// when the release asset exists; a download is never offered before.
const ToddsMacHosted = false

// ToddsRunsHere: the pinned build is for Apple silicon and offered once it is hosted.
func ToddsRunsHere() bool { return ToddsMacHosted && runtime.GOARCH == "arm64" }

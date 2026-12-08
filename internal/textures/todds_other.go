//go:build !windows && !linux && !darwin

package textures

// No todds is downloaded here: no release is pinned for this system (17 §2.2).
const (
	ToddsExecutable = "todds"
	ToddsZipURL     = ""
	ToddsZipSize    = 0
	ToddsZipSHA256  = ""
	ToddsMissing    = "Texture optimisation needs todds 0.4.1 (https://github.com/todds-encoder/todds/releases/tag/0.4.1). Put todds on PATH or set textures.todds to its full path."
)

// ToddsRunsHere: no release is downloaded on this system.
func ToddsRunsHere() bool { return false }

//go:build !windows && !linux

package textures

// No todds is downloaded here (macOS is not verified, 17 §5).
const (
	ToddsExecutable = "todds"
	ToddsZipURL     = ""
	ToddsZipSize    = 0
	ToddsZipSHA256  = ""
	ToddsMissing    = "Texture optimisation needs todds 0.4.1 (https://github.com/todds-encoder/todds/releases/tag/0.4.1). Put todds on PATH or set textures.todds to its full path."
)

// ToddsRunsHere: no release is downloaded on this system.
func ToddsRunsHere() bool { return false }

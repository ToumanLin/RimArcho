package textures

// The final release is pinned so a mirror cannot replace the encoder (17 §2.2).
const (
	ToddsExecutable = "todds.exe"
	ToddsZipURL     = "https://github.com/todds-encoder/todds/releases/download/0.4.1/todds_Windows_0.4.1.zip"
	ToddsZipSize    = 3846213
	ToddsZipSHA256  = "5ecec319eb49fc87b1a83a62bd0dbbfe8660967e68f0026393d42d3c54d870b8"
	ToddsMissing    = ToddsNotInstalled
)

// ToddsRunsHere: the Windows release runs on every supported Windows.
func ToddsRunsHere() bool { return true }

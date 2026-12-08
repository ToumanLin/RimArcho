//go:build !((windows || linux) && amd64)

package steamworks

import (
	"fmt"
	"io"
)

// Supported: this build talks to the Steam client (Windows x64 and Linux x64).
const Supported = false

// Worker: the Steam client calls are built for Windows x64 and Linux x64 only.
func Worker(action string, ids []uint64, w io.Writer) int {
	fmt.Fprintln(w, ErrorLine("Steam client calls work only on 64-bit Windows and Linux"))
	return 3
}

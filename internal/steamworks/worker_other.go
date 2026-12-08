//go:build !(((windows || linux) && amd64) || darwin)

package steamworks

import (
	"fmt"
	"io"
)

// Supported: this build talks to the Steam client (64-bit Windows and Linux, and macOS).
const Supported = false

// Worker: the Steam client calls are built for 64-bit Windows and Linux, and macOS only.
func Worker(action string, ids []uint64, w io.Writer) int {
	fmt.Fprintln(w, ErrorLine("Steam client calls work only on 64-bit Windows, Linux or macOS"))
	return 3
}

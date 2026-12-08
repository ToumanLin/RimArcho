//go:build !(((windows || linux) && amd64) || darwin)

package steamworks

import (
	"fmt"
	"io"
)

func PublishWorker(r PublishRequest, w io.Writer) int {
	fmt.Fprintln(w, ErrorLine("Workshop publishing works only on 64-bit Windows, Linux or macOS"))
	return 3
}

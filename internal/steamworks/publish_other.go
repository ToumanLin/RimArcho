//go:build !((windows || linux) && amd64)

package steamworks

import (
	"fmt"
	"io"
)

func PublishWorker(r PublishRequest, w io.Writer) int {
	fmt.Fprintln(w, ErrorLine("Workshop publishing works only on 64-bit Windows and Linux"))
	return 3
}

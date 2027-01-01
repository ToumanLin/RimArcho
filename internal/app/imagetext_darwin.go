package app

import (
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// imageTextSystem: the runtime library is built for macOS 14 and newer.
func imageTextSystem() bool {
	v, err := unix.Sysctl("kern.osproductversion")
	major, _, _ := strings.Cut(v, ".")
	n, e := strconv.Atoi(major)
	return err != nil || e != nil || n >= 14
}

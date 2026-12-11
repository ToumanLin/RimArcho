//go:build !windows

package feedback

import "syscall"

// platformUnreachable is empty: elsewhere the socket errors are syscall's own constants,
// which reachabilityError already matches.
var platformUnreachable []syscall.Errno

package app

import (
	"os"
	"syscall"
	"time"
)

// logCreationTime is the file's birth time, which APFS and HFS+ record (zero when the
// file system does not; logStart then uses the mtime).
func logCreationTime(_ string, fi os.FileInfo) time.Time {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st.Birthtimespec.Sec <= 0 {
		return time.Time{}
	}
	return time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec)
}

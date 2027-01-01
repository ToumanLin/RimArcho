package app

import (
	"io"
	"os"
)

// FollowCheck makes proc, started with --look look, the check p tells of changes.
func (p *CheckPace) FollowCheck(proc *os.Process, in io.Writer, look string) func() {
	return p.follow(proc, in, look)
}

// RanPct is ranPct.
var RanPct = ranPct

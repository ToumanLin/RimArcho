//go:build !windows && !linux

package machine

import "time"

func sleepClocks() (running, awake func() time.Duration, ok bool) { return nil, nil, false }

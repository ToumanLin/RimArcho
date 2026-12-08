//go:build !windows && !linux && !darwin

package machine

import "time"

func Read() Memory {
	return Memory{SampledAt: time.Now(), Error: "hardware memory probe is available on Windows only"}
}

// TotalRAM is the computer's physical memory in bytes (0: unknown).
func TotalRAM() int64 { return 0 }

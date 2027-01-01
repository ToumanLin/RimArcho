//go:build !windows

package app_test

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

const loweredPriority = "nice 10"

// normalPriority is what a check is raised to, whatever it was started with.
const normalPriority = "nice 0"

// processPriority is the nice value of this process's threads: "nice n" when they agree.
// On Linux each thread has its own (lowerPriority sets them all).
func processPriority() string {
	des, err := os.ReadDir("/proc/self/task")
	if err != nil {
		p, err := syscall.Getpriority(syscall.PRIO_PROCESS, 0)
		if err != nil {
			return err.Error()
		}
		return fmt.Sprintf("nice %d", nice(p))
	}
	seen := map[int]bool{}
	for _, de := range des {
		tid, _ := strconv.Atoi(de.Name())
		p, err := syscall.Getpriority(syscall.PRIO_PROCESS, tid)
		if err != nil {
			continue
		}
		seen[nice(p)] = true
	}
	var parts []string
	for n := range seen {
		parts = append(parts, fmt.Sprintf("nice %d", n))
	}
	return strings.Join(parts, ", ")
}

// nice: Linux's getpriority system call returns 20-nice (Go does not convert it).
func nice(p int) int {
	if runtime.GOOS == "linux" {
		return 20 - p
	}
	return p
}

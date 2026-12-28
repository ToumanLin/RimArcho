package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// ChildScan runs `<this executable> scan --env <name>` as a separate process with the same
// data directory, so the scan's memory never stays in an interface process (17 §3). It
// returns the command's output.
func ChildScan(home, envName string, flags ...string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return ChildScanExe(exe, home, envName, flags...)
}

// ChildMonitor runs `<this executable> monitor install` in a separate process (19 §6): the
// install may scan, and scans never run in an interface process.
func ChildMonitor(home, envName string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return ChildMonitorExe(exe, home, envName)
}

// ChildMonitorExe is ChildMonitor with an explicit archo executable.
func ChildMonitorExe(exe, home, envName string) (string, error) {
	args := []string{"monitor", "install"}
	if envName != "" {
		args = append(args, "--env", envName)
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = ChildEnv(home)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// ChildScanExe is ChildScan with an explicit archo executable; flags go to scan
// (--game-only).
func ChildScanExe(exe, home, envName string, flags ...string) (string, error) {
	return ChildScanProgress(exe, home, envName, nil, flags...)
}

// ChildScanProgress is ChildScanExe that hands the scan's progress lines to progress as
// they come (nil ignores them). They are left out of the returned output.
func ChildScanProgress(exe, home, envName string, progress func(ScanProgress), flags ...string) (string, error) {
	return ChildScanContext(context.Background(), exe, home, envName, progress, flags...)
}

// ChildScanContext is ChildScanProgress that ends the scan with ctx. What it had read is
// written in one step at its end, so a scan ended before leaves the library as it was.
func ChildScanContext(ctx context.Context, exe, home, envName string, progress func(ScanProgress), flags ...string) (string, error) {
	return childProgress(ctx, exe, home, envName, append([]string{"scan"}, flags...), progress)
}

// ChildSecurityRead runs `<exe> security --scan --library --progress --background` (05 §5.7):
// the installed Mods without a security report read for what they can do, below normal
// priority, after a window's scan. progress hears Mods read of those to read
// (ScanProgress.Security).
func ChildSecurityRead(exe, home, envName string, progress func(ScanProgress)) (string, error) {
	return childProgress(context.Background(), exe, home, envName, []string{"security", "--scan", "--library", "--background"}, progress)
}

// childProgress runs a command that writes scan progress lines (--progress, added when
// progress is set) and hands them to progress as they come.
func childProgress(ctx context.Context, exe, home, envName string, args []string, progress func(ScanProgress)) (_ string, err error) {
	if progress != nil {
		args = append(args, "--progress")
	}
	if envName != "" {
		args = append(args, "--env", envName)
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Env = ChildEnv(home)
	hideWindow(cmd)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		pw.Close()
		return "", err
	}
	if slices.Contains(args, "--background") {
		forget := backgroundHelpers.add(cmd.Process)
		defer func() {
			if forget() && err != nil {
				err = fmt.Errorf("%w (%v)", ErrHelperStopped, err)
			}
		}()
	}
	var out strings.Builder
	read := make(chan struct{})
	go func() {
		defer close(read)
		br := bufio.NewReader(pr)
		for {
			line, err := br.ReadString('\n')
			if strings.HasPrefix(line, "F4 ") {
				os.Stderr.WriteString(line) // the child's RIMARCHO_PERF spans join the window's log
			} else if p, ok := ParseScanProgress(line); ok {
				if progress != nil {
					progress(p)
				}
			} else {
				out.WriteString(line)
			}
			if err != nil {
				io.Copy(io.Discard, pr) // never block the child on a full pipe
				return
			}
		}
	}()
	err = cmd.Wait()
	pw.Close()
	<-read
	return out.String(), err
}

// backgroundHelpers are this process's running `--background` children (a security read, an
// automatic scan): work the player did not start, which picks up where it stopped next
// time. A self-update stops them instead of waiting for them as other RimArcho (17 §5.1).
var backgroundHelpers helperSet

// ErrHelperStopped: a background helper was stopped for a self-update; its work resumes
// next time.
var ErrHelperStopped = errors.New("stopped for the update")

type helperSet struct {
	mu      sync.Mutex
	procs   map[int]*os.Process
	stopped map[int]bool
}

// add records a running helper; the returned func forgets it once it has exited and says
// whether stop ended it.
func (h *helperSet) add(p *os.Process) func() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.procs == nil {
		h.procs, h.stopped = map[int]*os.Process{}, map[int]bool{}
	}
	h.procs[p.Pid] = p
	return func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		stopped := h.stopped[p.Pid]
		delete(h.procs, p.Pid)
		delete(h.stopped, p.Pid)
		return stopped
	}
}

// has reports whether pid is one of this process's background helpers.
func (h *helperSet) has(pid int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.procs[pid] != nil
}

// stop ends every background helper; their callers see them fail as stopped.
func (h *helperSet) stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for pid, p := range h.procs {
		h.stopped[pid] = true
		p.Kill()
	}
}

// ScanProgressLine is how `archo scan` reports its progress on stderr.
func ScanProgressLine(p ScanProgress) string {
	switch {
	case p.Listing:
		return "progress: scan listing"
	case p.Saving:
		return fmt.Sprintf("progress: scan saving %d", p.Total)
	case p.Security:
		return fmt.Sprintf("progress: scan security %d/%d", p.Done, p.Total)
	}
	return fmt.Sprintf("progress: scan mods %d/%d", p.Done, p.Total)
}

var scanProgressRe = regexp.MustCompile(`^progress: scan (?:(mods|security) (\d+)/(\d+)|saving (\d+)|(listing))$`)

// ParseScanProgress reads a ScanProgressLine back.
func ParseScanProgress(line string) (ScanProgress, bool) {
	m := scanProgressRe.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return ScanProgress{}, false
	}
	switch {
	case m[5] != "":
		return ScanProgress{Listing: true}, true
	case m[4] != "":
		n, _ := strconv.Atoi(m[4])
		return ScanProgress{Saving: true, Done: n, Total: n}, true
	}
	d, _ := strconv.Atoi(m[2])
	t, _ := strconv.Atoi(m[3])
	return ScanProgress{Security: m[1] == "security", Done: d, Total: t}, true
}

// stripScanProgress drops a scan's progress lines from a command's output.
func stripScanProgress(out string) string {
	if !strings.Contains(out, "progress: scan ") {
		return out
	}
	var b strings.Builder
	for _, l := range strings.SplitAfter(out, "\n") {
		if _, ok := ParseScanProgress(l); !ok {
			b.WriteString(l)
		}
	}
	return b.String()
}

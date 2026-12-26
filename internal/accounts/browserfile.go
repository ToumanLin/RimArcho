package accounts

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type HostedFile struct{ URL string }

func (*HostedFile) Error() string { return "File hosted on GitGud" }
func (*HostedFile) Unwrap() error { return ErrExternalFile }
func handoff(raw string) string {
	u, e := url.Parse(raw)
	if e == nil && u.Host == "gitgud.io" && externalFileURL(raw) && u.RawQuery == "" && u.Fragment == "" && len(raw) < 512 && strings.Contains(u.Path, "/-/archive/") && strings.HasSuffix(u.Path, ".zip") {
		return "gitgud " + raw
	}
	return "external"
}

var ErrExternalFile = errors.New("This file is hosted outside LoversLab")
var ErrFileInterrupted = errors.New("Download interrupted. Retry or download manually.")
var ErrFileCanceled = errors.New("Download cancelled")

const maxBrowserFile = 1 << 30

type browserTransfer struct {
	out              io.Writer
	page, name, path string
	complete         bool

	progress func(int64, int64)
}

func validBrowserPage(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && !blockedNavigation(raw, false) && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && regexp.MustCompile("^/files/file/[0-9]+[-a-zA-Z0-9_]*/?$").MatchString(u.EscapedPath())
}
func sameFilePage(a, b string) bool {
	if !validBrowserPage(a) || !validBrowserPage(b) {
		return false
	}
	id := regexp.MustCompile("/files/file/[0-9]+")
	return id.FindString(a) == id.FindString(b)
}

// A user-clicked download link can target a new window. Keep the current
// file's site actions in the isolated transfer window, never the login host.
func filePopup(page, current, target string, user bool) string {
	if !user || !sameFilePage(page, strings.Split(current, "?")[0]) {
		return ""
	}
	if externalFileURL(target) {
		if action := handoff(target); action != "external" {
			return action
		}
		return ""
	}
	u, err := url.Parse(target)
	if err != nil || !sameFilePage(page, strings.Split(target, "?")[0]) || u.Fragment != "" {
		return ""
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query["do"]) != 1 || query.Get("do") != "download" {
		return ""
	}
	return "navigate"
}

func externalFileURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Port() == "" && !SiteHost(u.Hostname())
}

// BrowserFile isolates one user-selected download from the login-only host.
// Only a public file page and a random basename travel to the child on stdin.
func BrowserFile(dir, page string, progress func(int64, int64)) (string, error) {
	if runtime.GOOS != "windows" || !validBrowserPage(page) || privateDir(dir) != nil {
		return "", ErrSession
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", ErrSession
	}
	d := &browserTransfer{page: page, name: hex.EncodeToString(b[:]), progress: progress}
	d.path = filepath.Join(dir, d.name+".zip")
	err := launchHost(dir, false, nil, d)
	if err != nil {
		_ = os.Remove(d.path)
		return "", err
	}
	return d.path, nil
}
func (d *browserTransfer) run(cmd *exec.Cmd) error {
	cmd.Stdin = strings.NewReader(d.page + " " + d.name + "\n")
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return ErrFileInterrupted
	}
	// not scheduled: a watchdog for one user-initiated browser download.
	deadline := time.AfterFunc(25*time.Minute, func() { _ = cmd.Process.Kill() })
	defer deadline.Stop()
	scan := bufio.NewScanner(out)
	status := ""
	for scan.Scan() {
		var n, total int64
		line := scan.Text()
		if _, e := fmt.Sscan(line, &n, &total); e == nil && n >= 0 && n <= maxBrowserFile {
			if d.progress != nil {
				d.progress(n, total)
			}
		} else {
			status = line
		}
	}
	if cmd.Wait() != nil {
		return ErrFileInterrupted
	}
	if raw, ok := strings.CutPrefix(status, "gitgud "); ok && handoff(raw) == status {
		return &HostedFile{raw}
	}
	switch status {
	case "external":
		return ErrExternalFile
	case "cancel":
		return ErrFileCanceled
	case "complete":
		if f, e := os.Lstat(d.path); e == nil && f.Mode().IsRegular() && f.Size() > 0 && f.Size() <= maxBrowserFile && safePath(d.path) == nil {
			return nil
		}
	}
	return ErrFileInterrupted
}

func (s *Session) fileHost(in io.Reader, out io.Writer) int {
	d := &browserTransfer{out: out}
	if runtime.GOOS != "windows" {
		return 1
	}
	if _, e := fmt.Fscan(in, &d.page, &d.name); e != nil || !validBrowserPage(d.page) || !regexp.MustCompile("^[a-f0-9]{32}$").MatchString(d.name) {
		return 1
	}
	d.path = filepath.Join(s.dir, d.name+".zip")
	if _, e := os.Lstat(d.path); !os.IsNotExist(e) {
		return 1
	}
	s.title = "RimArcho | LoversLab — Choose a ZIP file"
	s.transfer = d
	if err := s.login(false); err != nil {
		return 1
	}
	if !d.complete {
		fmt.Fprintln(out, "cancel")
	}
	return 0
}

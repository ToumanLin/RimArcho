package app

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// SealResponsePipes keeps the window's answers to its page out of the helper processes.
//
// On Linux, Wails up to v3.0.0-beta.28 (webview.pipe) answered each page request through a
// pipe made without close-on-exec. A helper started while an answer is under way inherited
// the write end, and WebKit then waited for the end of that answer until the helper exited:
// the page's `await` of a call that only starts work in the background returned minutes
// later, after the event that the work had ended (VM round 13, finding 1). Wails v3.2.0 sets
// the flag as it makes the pipe; this stays as a guard. The pipe is made when the response's
// header goes out, so the header is written under the lock Go holds while it forks
// (syscall.ForkLock): no helper starts between the pipe and its close-on-exec flag.
// The body is written without the lock, since it can wait for the page to read.
//
// Writing the header waits for GTK's main thread, so that thread must not start a process.
func SealResponsePipes(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		s := &sealedResponse{ResponseWriter: rw}
		next.ServeHTTP(s, r)
		if s.code != 0 {
			s.send(nil)
		}
	})
}

type sealedResponse struct {
	http.ResponseWriter
	code int
	sent bool
}

func (s *sealedResponse) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (s *sealedResponse) WriteHeader(code int) {
	if s.code != 0 {
		return
	}
	s.code = code
	// Without a type, Wails holds the header back to guess it from the body: so does this.
	if s.Header().Get("Content-Type") != "" {
		s.send(nil)
	}
}

func (s *sealedResponse) Write(b []byte) (int, error) {
	if s.code == 0 {
		s.code = http.StatusOK
	}
	if !s.sent {
		s.send(b)
	}
	return s.ResponseWriter.Write(b)
}

func (s *sealedResponse) Flush() {
	if s.code != 0 && !s.sent {
		s.send(nil)
	}
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// send writes the header, body being the start of what follows.
func (s *sealedResponse) send(body []byte) {
	if s.sent {
		return
	}
	s.sent = true
	if s.Header().Get("Content-Type") == "" && len(body) > 0 {
		s.Header().Set("Content-Type", http.DetectContentType(body))
	}
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	s.ResponseWriter.WriteHeader(s.code)
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush() // a header still held back for want of a type goes out now
	}
	sealPipes()
}

// sealPipes marks every pipe of this process close-on-exec. What a helper is meant to get
// (its stdin, stdout) is a copy made in the helper, which this does not touch.
func sealPipes() {
	d, err := os.Open("/proc/self/fd")
	if err != nil {
		return
	}
	names, _ := d.Readdirnames(-1)
	d.Close()
	for _, n := range names {
		fd, err := strconv.Atoi(n)
		if err != nil || fd < 3 {
			continue
		}
		flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
		if err != nil || flags&unix.FD_CLOEXEC != 0 {
			continue
		}
		if to, err := os.Readlink("/proc/self/fd/" + n); err == nil && strings.HasPrefix(to, "pipe:") {
			_, _ = unix.FcntlInt(uintptr(fd), unix.F_SETFD, flags|unix.FD_CLOEXEC)
		}
	}
}

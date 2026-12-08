package textures

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"runtime"
	"sync"
)

// The upstream Linux release, pinned like the Windows one (17 §2.2). It links the system
// libstdc++ dynamically and needs GLIBCXX_3.4.32 (GCC 13.2's): Ubuntu 24.04, Debian 13,
// Fedora 39, Arch and newer have it; Ubuntu 22.04 and Debian 12 do not, and get
// ToddsMissing instead of a download that would not start (ToddsRunsHere).
const (
	ToddsExecutable = "todds"
	ToddsZipURL     = "https://github.com/todds-encoder/todds/releases/download/0.4.1/todds_Linux_x86_64_0.4.1.zip"
	ToddsZipSize    = 12013528
	ToddsZipSHA256  = "012787f95bca91d00aa5baaad87ace528fa9d39a478d3377107812cf376f1b11"
	ToddsMissing    = "Texture optimisation needs a Linux todds. The todds 0.4.1 download (https://github.com/todds-encoder/todds/releases/tag/0.4.1) needs a newer system (Ubuntu 24.04, Debian 13, Fedora 39, Arch or newer); on this one, build todds from source. Then put todds on PATH or set textures.todds to its full path."
)

// toddsNeeds is the symbol version the pinned release's todds requires of libstdc++.
const toddsNeeds = "GLIBCXX_3.4.32"

// libstdcxxPaths are where distributions keep the C++ runtime the loader would pick.
var libstdcxxPaths = []string{
	"/lib/x86_64-linux-gnu/libstdc++.so.6",     // Debian, Ubuntu
	"/usr/lib/x86_64-linux-gnu/libstdc++.so.6", // Debian, Ubuntu (merged /usr)
	"/usr/lib64/libstdc++.so.6",                // Fedora, openSUSE
	"/lib64/libstdc++.so.6",                    // Fedora, openSUSE
	"/usr/lib/libstdc++.so.6",                  // Arch
}

var toddsRuns struct {
	once sync.Once
	ok   bool
}

// ToddsRunsHere reports whether the pinned todds release runs on this system: an x86-64
// machine whose libstdc++ has the symbol version it needs. It reads the library once.
func ToddsRunsHere() bool {
	toddsRuns.once.Do(func() { toddsRuns.ok = toddsRunsWith(runtime.GOARCH, libstdcxxPaths) })
	return toddsRuns.ok
}

// toddsRunsWith: goarch is amd64 and the first libstdc++ found among libs has toddsNeeds.
func toddsRunsWith(goarch string, libs []string) bool {
	if goarch != "amd64" {
		return false
	}
	for _, p := range libs {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		ok := hasVersionString(f, toddsNeeds)
		f.Close()
		return ok
	}
	return false
}

// hasVersionString looks for want as a NUL-terminated string (an ELF version name).
func hasVersionString(r io.Reader, want string) bool {
	needle := append([]byte(want), 0)
	br := bufio.NewReaderSize(r, 1<<16)
	var tail []byte
	buf := make([]byte, 1<<16)
	for {
		n, err := br.Read(buf)
		chunk := append(tail, buf[:n]...)
		if i := bytes.Index(chunk, needle); i >= 0 && (i == 0 || chunk[i-1] == 0) {
			return true
		}
		if len(chunk) >= len(needle) {
			tail = append([]byte(nil), chunk[len(chunk)-len(needle):]...)
		} else {
			tail = chunk
		}
		if err != nil {
			return false
		}
	}
}

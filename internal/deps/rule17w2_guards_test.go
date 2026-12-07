package deps

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// rule17LookPath is a PATH lookup in product code, with its argument.
var rule17LookPath = regexp.MustCompile(`LookPath\(([^)]*)\)`)

// 17 §2.1: version probes run outside the cache lock: a probe that hangs does not hold up
// the lookup of another program.
func TestRule17ProbesOutsideCacheLock(t *testing.T) {
	f, _ := fixture(t)
	slow := file(t, filepath.Join(t.TempDir(), "slow.exe"))
	quick := file(t, filepath.Join(t.TempDir(), "quick.exe"))
	release, started := make(chan struct{}), make(chan struct{})
	f.Version = func(name, path string) (string, error) {
		if path == slow {
			close(started)
			<-release
		}
		return "1", nil
	}
	go f.version("a", slow)
	<-started
	done := make(chan struct{})
	go func() { f.version("b", quick); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("a hanging probe held up another program's version lookup")
	}
	close(release)
}

// 17 §2.1: only deps discovers todds and SteamCMD. Outside this package no code looks
// them up on PATH; the one PATH lookup by a variable name is the Finder hook App.Deps gives
// this package (internal/app/deps.go).
func TestRule17OnlyDepsLooksUpTools(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, dir := range []string{"internal", "cmd"} {
		filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			rel = filepath.ToSlash(rel)
			if strings.HasPrefix(rel, "internal/deps/") || strings.HasPrefix(rel, "internal/testkit/") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, m := range rule17LookPath.FindAllStringSubmatch(string(b), -1) {
				arg := strings.ToLower(m[1])
				if strings.Contains(arg, "todds") || strings.Contains(arg, "steamcmd") {
					t.Errorf("%s looks up %s itself; ask deps (app.Deps)", rel, m[1])
				}
				if !strings.HasPrefix(m[1], `"`) && rel != "internal/app/deps.go" {
					t.Errorf("%s: LookPath(%s) by a variable name may find todds or SteamCMD; ask deps", rel, m[1])
				}
			}
			return nil
		})
	}
}

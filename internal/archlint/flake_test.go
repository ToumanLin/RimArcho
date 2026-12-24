package archlint

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// flakeMatch finds the pattern flake.nix gives builtins.match for CHANGELOG.md's headings.
var flakeMatch = regexp.MustCompile(`builtins\.match "((?:[^"\\]|\\.)*)" l;`)

// flakeVersion is the version flake.nix stamps a Nix build with (before "+nix.<commit>"): the
// first CHANGELOG.md line its pattern matches in full, as builtins.match does.
func flakeVersion(t *testing.T, flake, changelog string) string {
	t.Helper()
	m := flakeMatch.FindStringSubmatch(flake)
	if m == nil {
		t.Fatal(`17 §5: flake.nix no longer reads its version with builtins.match "<pattern>" l over CHANGELOG.md; update this test with it`)
	}
	pattern := strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(m[1])
	re, err := regexp.Compile(`^(?:` + pattern + `)$`)
	if err != nil {
		t.Fatalf("flake.nix's pattern %q: %v", pattern, err)
	}
	for _, line := range strings.Split(strings.ReplaceAll(changelog, "\r\n", "\n"), "\n") {
		if g := re.FindStringSubmatch(line); g != nil {
			return g[1]
		}
	}
	return ""
}

// changelogNewest is the newest released version, as the changelog check reads the headings.
func changelogNewest(changelog string) string {
	for _, line := range strings.Split(strings.ReplaceAll(changelog, "\r\n", "\n"), "\n") {
		if m := changelogVersion.FindStringSubmatch(line); m != nil {
			return m[1] + "." + m[2] + "." + m[3] + m[4]
		}
	}
	return ""
}

// TestArchFlakeVersionFromChangelog: 17 §5: a Nix build says the version CHANGELOG.md's newest
// release heading names, the version a release commit is published as (publish-github.ps1
// refuses any other), so the flake and the release builds cannot drift: the flake's pattern
// takes every heading the changelog check accepts, prereleases and headings without a date
// included (VM 2026-12-10: a flake must not skip a heading and report an older release).
func TestArchFlakeVersionFromChangelog(t *testing.T) {
	t.Parallel()
	root, _ := repoRoot(t)
	flake, err := os.ReadFile(filepath.Join(root, "flake.nix"))
	if err != nil {
		t.Fatal(err)
	}
	changelog, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := flakeVersion(t, string(flake), string(changelog)), changelogNewest(string(changelog)); got != want || want == "" {
		t.Errorf("17 §5: flake.nix reads version %q from CHANGELOG.md, the newest release heading is %q", got, want)
	}
	for _, c := range []string{
		"## Unreleased\n- x\n## 1.1.11 — 2026-12-11\n## 1.1.10 — 2026-12-06\n",
		"## Unreleased\n## 1.1.11\n## 1.1.10 — 2026-12-06\n",
		"## Unreleased\n## 1.2.0-rc1 — 2026-12-20\n## 1.1.11 — 2026-12-11\n",
		"## Unreleased\n## 1.2.0-rc.2\n## 1.1.11\n",
	} {
		if got, want := flakeVersion(t, string(flake), c), changelogNewest(c); got != want || want == "" {
			t.Errorf("17 §5: for %q flake.nix reads %q, the changelog check %q", c, got, want)
		}
	}
	if !strings.Contains(string(flake), `version = "${released}+nix.`) || !strings.Contains(string(flake), "$pkg.Version=${version}") {
		t.Error("17 §5: flake.nix no longer stamps buildinfo.Version with the CHANGELOG version; update this test with it")
	}
}

var flakeGoSum = regexp.MustCompile(`# Goes with go\.sum ([0-9a-f]{64})`)

// TestArchNixVendorHash: 17 §5: flake.nix's vendorHash is of the modules go.sum names, so a
// changed go.sum needs a new one or every Nix build stops (1.3.0-rc1: go.sum changed, the
// hash did not). Only Nix can compute it; the comment above it says which go.sum it is for.
func TestArchNixVendorHash(t *testing.T) {
	t.Parallel()
	root, _ := repoRoot(t)
	flake, err := os.ReadFile(filepath.Join(root, "flake.nix"))
	if err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%x", sha256.Sum256(bytes.ReplaceAll(sum, []byte("\r\n"), []byte("\n"))))
	if m := flakeGoSum.FindSubmatch(flake); m == nil || string(m[1]) != want {
		t.Errorf("17 §5: go.sum changed and flake.nix's vendorHash did not: run `nix build .#default` (Linux-Test, a nixos/nix container), put the hash it reports in vendorHash, then set the comment above it to: Goes with go.sum %s", want)
	}
}

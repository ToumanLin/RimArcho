package steamworks

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 11 §2 "Only Valve's library": on Windows the worker loads steam_api64.dll only when its
// embedded Authenticode signature checks out (WinVerifyTrust) and names Valve as the signer. A
// pirated game's Steam emulator (unsigned, or signed by anyone else) is refused before any of
// its code runs, by CheckLib and again by the worker's load, so an earlier copy in RimArcho's
// runtime folder is not loaded either; its error says NotValve.
func TestRule11OnlyValveSteamLibrary(t *testing.T) {
	dir := t.TempDir()

	// an unsigned stand-in: a real PE file (this test binary, which nobody signed) under the
	// library's name, and a file that is not a PE at all
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pe := filepath.Join(dir, "pe", LibName)
	copyTo(t, self, pe)
	junk := filepath.Join(dir, "junk", LibName)
	os.MkdirAll(filepath.Dir(junk), 0o755)
	os.WriteFile(junk, []byte("SOVEREIGN stand-in"), 0o644)
	for _, p := range []string{pe, junk} {
		err := CheckLib(p)
		if err == nil || !strings.Contains(err.Error(), NotValve) {
			t.Errorf("%s: %v, want a refusal saying %q", p, err, NotValve)
		}
		// the worker's load refuses it too, before LoadLibrary
		if _, err := load(p); err == nil || !strings.Contains(err.Error(), NotValve) {
			t.Errorf("load %s: %v", p, err)
		}
	}
	if err := CheckLib(pe); !strings.Contains(err.Error(), "not signed") {
		t.Errorf("unsigned PE: %v", err)
	}

	// trusted, but not Valve's: a file Windows trusts, signed by someone else, is refused with
	// its signer named
	for _, p := range []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Git", "git-bash.exe"),
	} {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		signer, err := authenticodeSigner(p)
		if err != nil || signer == "" {
			t.Errorf("%s: signer %q, %v", p, signer, err)
			continue
		}
		stand := filepath.Join(dir, "signed", LibName)
		copyTo(t, p, stand)
		if err := CheckLib(stand); err == nil || !strings.Contains(err.Error(), "signed by "+signer) {
			t.Errorf("signed by %s: %v", signer, err)
		}
		// a byte changed after signing breaks the signature
		b, _ := os.ReadFile(stand)
		b[len(b)/2] ^= 0xff
		os.WriteFile(stand, b, 0o644)
		if _, err := authenticodeSigner(stand); err == nil {
			t.Errorf("%s changed after signing still verifies", p)
		}
		break
	}

	// a file that changes is checked again (the answer is kept by size and time only)
	os.WriteFile(junk, []byte("another stand-in, longer"), 0o644)
	if err := CheckLib(junk); err == nil {
		t.Error("changed file passed")
	}
}

// 11 §2: the signer names Valve's libraries carry.
func TestRule11ValveSigner(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"Valve Corp.": true, "Valve Corporation": true, " Valve Corp. ": true,
		"": false, "Valve": false, "SOVEREIGN": false, "Microsoft Corporation": false, "Valve Corp. Emu": false,
	} {
		if IsValveSigner(name) != want {
			t.Errorf("%q: %v", name, !want)
		}
	}
}

func copyTo(t *testing.T, src, dst string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(dst), 0o755)
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	out.Close()
}

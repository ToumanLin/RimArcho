//go:build windows || cgo

package gui

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// The approved touch pictures (16 §7.1 "Touch"): SHA-256 over "<sha256>  <name>\n" of each, by name.
const archoPatImages = "509c74e5f19a7f39fba90a8c1942cdaeed51d24a7175006ef3e3885d9f838dae"

func TestArchoTouchFiles(t *testing.T) {
	t.Parallel()
	const dir = "assets/archo/archo-s/pat"
	data, err := fs.ReadFile(assets, dir+"/pat.json")
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		Frames, Extra []map[string]any
		Faces         map[string]any
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	want := []string{"pat.json"}
	for i := range meta.Frames {
		want = append(want, fmt.Sprintf("%02d.webp", i))
	}
	for i := range meta.Extra {
		want = append(want, fmt.Sprintf("x%02d.webp", i))
	}
	for face := range maps.Keys(meta.Faces) {
		want = append(want, face+".webp")
	}
	slices.Sort(want)
	entries, err := fs.ReadDir(assets, dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	sums := sha256.New()
	for _, e := range entries { // sorted by name
		got = append(got, e.Name())
		if e.Name() == "pat.json" {
			continue
		}
		b, err := fs.ReadFile(assets, dir+"/"+e.Name())
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(sums, "%x  %s\n", sha256.Sum256(b), e.Name())
	}
	if !slices.Equal(got, want) {
		t.Errorf("files %v, pat.json needs %v", got, want)
	}
	if sum := fmt.Sprintf("%x", sums.Sum(nil)); sum != archoPatImages {
		t.Errorf("the pictures changed: %s", sum)
	}
}

// The page reads every touch picture in one request and splits it by each file's own length.
func TestArchoTouchResponse(t *testing.T) {
	t.Parallel()
	files, err := fs.Sub(assets, "assets")
	if err != nil {
		t.Fatal(err)
	}
	res := httptest.NewRecorder()
	handler(nil, files).ServeHTTP(res, httptest.NewRequest("GET", "/archo/archo-s/pat/all", nil))
	if res.Code != 200 || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", res.Code, res.Header())
	}
	names, err := fs.Glob(files, "archo/archo-s/pat/*.webp")
	if err != nil || len(names) < 100 {
		t.Fatal(len(names), err)
	}
	rest := res.Body.Bytes()
	for _, name := range names {
		want, err := fs.ReadFile(files, name)
		if err != nil {
			t.Fatal(err)
		}
		if len(rest) < 8 || string(rest[:4]) != "RIFF" {
			t.Fatalf("%s does not start where the file before it ends", name)
		}
		n := min(int(binary.LittleEndian.Uint32(rest[4:]))+8, len(rest))
		if !bytes.Equal(rest[:n], want) {
			t.Fatalf("%s is not the file", name)
		}
		rest = rest[n:]
	}
	if len(rest) != 0 {
		t.Errorf("%d bytes after the last file", len(rest))
	}
	res = httptest.NewRecorder()
	handler(nil, fstest.MapFS{}).ServeHTTP(res, httptest.NewRequest("GET", "/archo/archo-s/pat/all", nil))
	if res.Code != 404 {
		t.Errorf("without pictures: %d", res.Code)
	}
}

// A rebuild of the clips keeps pat/; --headpat replaces it, and a page that cannot be read does not.
func TestArchoPackBuildKeepsTouchFiles(t *testing.T) {
	t.Parallel()
	python := ""
	for _, name := range []string{"python", "python3"} {
		// Windows has a "python" that only opens the Store
		if out, err := hide.Cmd(exec.Command(name, "-c", "print(6*7)")).Output(); err == nil && strings.TrimSpace(string(out)) == "42" {
			python = name
			break
		}
	}
	if python == "" {
		t.Skip("no Python")
	}
	script, err := filepath.Abs("../../../scripts/archopack")
	if err != nil {
		t.Fatal(err)
	}
	src, out := t.TempDir(), t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// main() itself, with stand-ins for what needs Pillow
	const run = `import sys
sys.path.insert(0, sys.argv.pop(1))
sys.modules["PIL"] = None  # not installed
import build
class Frame:
    def save(self, path, **kw): open(path, "wb").write(b"new")
build.Image = None if "--only-headpat" in sys.argv else object()
build.frames = lambda src, clip: [Frame()] * 4
build.framed = lambda f, width: f
build.top_clear = lambda fr: 9
build.held = lambda fr: (fr, [66] * len(fr))
def save(path, *a): open(path, "wb").write(b"new"); return 3
build.save = save
build.main()`
	build := func(args ...string) error {
		cmd := exec.Command(python, append([]string{"-B", "-c", run, script, "--src", src, "--out", out}, args...)...)
		msg, err := hide.Cmd(cmd).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return nil
	}
	check := func(step string, want map[string]string) {
		t.Helper()
		for name, text := range want {
			b, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
			if text == "" && os.IsNotExist(err) {
				continue
			}
			if string(b) != text {
				t.Errorf("%s: %s is %q (%v), want %q", step, name, b, err, text)
			}
		}
	}
	write(filepath.Join(src, "clips.json"), `{"phases":36,"k":12,"expressions":["wink"]}`)
	write(filepath.Join(out, "anim", "old.webp"), "old")
	write(filepath.Join(out, "pat", "00.webp"), "kept")
	if err := build(); err != nil {
		t.Fatal(err)
	}
	check("clips", map[string]string{"pat/00.webp": "kept", "anim/old.webp": "", "anim/wink-in.webp": "new", "stills/idle@360.webp": "new"})

	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	page := filepath.Join(src, "page.html")
	write(page, "<script>\nconst DATA = broken;\n")
	if build("--only-headpat", "--headpat", page) == nil {
		t.Error("a page without DATA was taken")
	}
	write(page, "<script>\nconst DATA = {\"frames\":[{\"x\":0,\"file\":\"YQ==!\"}],\"extra\":[],\"faces\":{},\"head\":\"\"};\n")
	if build("--only-headpat", "--headpat", page) == nil {
		t.Error("a damaged picture was taken")
	}
	check("damaged pages", map[string]string{"pat/00.webp": "kept"})

	write(page, fmt.Sprintf("<script>\nconst DATA = {\"frames\":[{\"x\":0.5,\"file\":%q}],\"extra\":[{\"d\":1,\"file\":%q}],\"faces\":{\"shy\":{\"w\":8,\"file\":%q}},\"head\":\"1%% 2%%\",\"stills\":{\"happy\":%q}};\n",
		b64("a\r\n"), b64("b"), b64("c"), b64("d")))
	write(filepath.Join(out, "pat", "07.webp"), "old")
	if err := build("--only-headpat", "--headpat", page); err != nil {
		t.Fatal(err)
	}
	check("--only-headpat", map[string]string{
		"pat/00.webp": "a\r\n", "pat/x00.webp": "b", "pat/shy.webp": "c", "pat/07.webp": "", "anim/wink-in.webp": "new",
		"pat/pat.json": `{"frames":[{"x":0.5}],"extra":[{"d":1}],"faces":{"shy":{"w":8}},"head":"1% 2%"}` + "\n",
	})
}

func TestArchoMotionStartupAndSettings(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	api := NewAPI(e.App, nil)
	t.Cleanup(api.Close)
	if got := api.Init().ArchoMotion; got != "live" {
		t.Fatalf("default motion: %q", got)
	}
	for _, value := range []string{"still", "live"} {
		if _, err := api.ApplySetting([]string{"config", "set", "ui.archo.motion", "{}"}, value); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(api.Init())
		if err != nil {
			t.Fatal(err)
		}
		var payload map[string]any
		if err := json.Unmarshal(data, &payload); err != nil {
			t.Fatal(err)
		}
		if payload["archoMotion"] != value {
			t.Fatalf("saved motion %q, payload: %s", value, data)
		}
	}
	if _, err := api.ApplySetting([]string{"config", "set", "ui.archo.motion", "{}"}, "invalid"); err == nil {
		t.Fatal("GUI accepted invalid motion")
	}
	if got := api.Init().ArchoMotion; got != "live" {
		t.Fatalf("invalid motion overwrote saved value: %q", got)
	}
}

// TestRule16ArchoOffStart: with ui.archo.show off the page starts with archoMotion "off" (every
// figure's way to stay away) and archo false; the window's icon follows the setting at once,
// each change once; the ? help leaves out q (her quick buttons); the guide's choice reads the
// setting (16 §2.15, §7.1, §8.6).
func TestRule16ArchoOffStart(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	api := NewAPI(e.App, nil)
	t.Cleanup(api.Close)
	var icons []bool
	api.icon.start(true, func(archo bool) { icons = append(icons, archo) })
	hasQ := func() bool {
		for _, r := range api.Keys("plan") {
			if r.Keys == "q" {
				return true
			}
		}
		return false
	}
	if s := api.Init(); !s.Archo || s.ArchoMotion != "live" || len(icons) != 0 || !hasQ() || !api.GuideChoices().Archo {
		t.Fatalf("on: %v %q, icons %v, q %v", s.Archo, s.ArchoMotion, icons, hasQ())
	}
	if _, err := api.ApplySetting([]string{"config", "set", "ui.archo.motion", "{}"}, "still"); err != nil {
		t.Fatal(err)
	}
	if _, err := api.ApplySetting([]string{"config", "set", "ui.archo.show", "{}"}, "off"); err != nil {
		t.Fatal(err)
	}
	s := api.Init()
	api.Init()
	if s.Archo || s.ArchoMotion != "off" || !slices.Equal(icons, []bool{false}) || hasQ() || api.GuideChoices().Archo {
		t.Fatalf("off: %v %q, icons %v, q %v", s.Archo, s.ArchoMotion, icons, hasQ())
	}
	if _, err := api.ApplySetting([]string{"config", "set", "ui.archo.show", "{}"}, "on"); err != nil {
		t.Fatal(err)
	}
	if s := api.Init(); !s.Archo || s.ArchoMotion != "still" || !slices.Equal(icons, []bool{false, true}) {
		t.Fatalf("on again: %v %q, icons %v", s.Archo, s.ArchoMotion, icons)
	}
}

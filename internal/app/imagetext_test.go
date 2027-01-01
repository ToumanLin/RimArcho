package app

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/imgtext"
)

// textApp has a reader of three small files served under two names, and a helper the test
// plays: say gives each picture's result; nil fails it.
type textApp struct {
	*App
	mu     sync.Mutex
	got    []string // downloads: host and range
	runs   [][]string
	files  map[string][]byte // path → body
	broken map[string]string // host → how it fails: "down", "wrong", "whole"
	say    func(name string) *imgtext.Result
	checks error
	given  []string // the originals the helper was given
	pics   int      // picture downloads
	off    bool     // the picture host is down
}

func sumOf(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func imageTextApp(t *testing.T) *textApp {
	t.Helper()
	x := &textApp{files: map[string][]byte{}, broken: map[string]string{}}
	x.App = imageApp(t, x.serve)
	if err := x.Store.SetMeta("cfg:local.dir", filepath.Join(x.Home, "local")); err != nil {
		t.Fatal(err)
	}
	// the runtime is a packed member of an archive, the models are plain files
	lib := []byte(strings.Repeat("runtime ", 200))
	var packed bytes.Buffer
	z, _ := flate.NewWriter(&packed, 9)
	z.Write(lib)
	z.Close()
	x.files["/lib"] = slices.Concat([]byte("archive head"), packed.Bytes(), []byte("archive tail"))
	x.files["/det"], x.files["/rec"] = []byte("detector"), []byte("recogniser")
	at := func(p string) []string { return []string{"https://one.invalid" + p, "https://two.invalid" + p} }
	x.ImageTextFiles = []imgtext.File{
		{Name: imgtext.RuntimeFile, URLs: at("/lib"), Size: int64(len(lib)), SHA256: sumOf(lib), Off: 12, Packed: int64(packed.Len())},
		{Name: imgtext.DetFile, URLs: at("/det"), Size: 8, SHA256: sumOf(x.files["/det"])},
		{Name: imgtext.RecFile, URLs: at("/rec"), Size: 10, SHA256: sumOf(x.files["/rec"])},
	}
	x.ImageTextRunner = x.run
	return x
}

func (x *textApp) serve(r *http.Request) (*http.Response, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	host, rng := r.URL.Hostname(), r.Header.Get("Range")
	answer := func(code int, b []byte) (*http.Response, error) {
		return &http.Response{StatusCode: code, Status: http.StatusText(code), Header: http.Header{}, ContentLength: int64(len(b)), Body: io.NopCloser(bytes.NewReader(b)), Request: r}, nil
	}
	if host == "images.steamusercontent.com" {
		x.pics++
		if x.off {
			return nil, errors.New("offline")
		}
		if strings.Contains(r.URL.Path, "gone") {
			return answer(404, nil)
		}
		return answer(200, x.files[r.URL.Path])
	}
	b, ok := x.files[r.URL.Path]
	if !ok {
		return nil, fmt.Errorf("unexpected request for %s", r.URL)
	}
	var from, to int
	if _, err := fmt.Sscanf(rng, "bytes=%d-%d", &from, &to); err != nil {
		return nil, err
	}
	if to > from {
		x.got = append(x.got, host+r.URL.Path)
	}
	switch x.broken[host] {
	case "down":
		return nil, errors.New("no route to host")
	case "wrong":
		b = bytes.Repeat([]byte("x"), len(b))
	case "whole":
		return answer(200, b)
	}
	return answer(206, b[from:to+1])
}

// run plays the helper process.
func (x *textApp) run(ctx context.Context, args []string, line func(string)) error {
	x.mu.Lock()
	x.runs = append(x.runs, args)
	x.mu.Unlock()
	if args[0] == "--check" {
		return x.checks
	}
	for _, task := range args {
		name, from, _ := strings.Cut(task, "/")
		if strings.HasPrefix(from, originalsPrefix) {
			b, err := os.ReadFile(filepath.Join(x.cacheDir("image-text"), from, name))
			if err != nil {
				return err
			}
			x.mu.Lock()
			x.given = append(x.given, string(b))
			x.mu.Unlock()
		}
		r := x.say(task)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if r == nil {
			return errors.New("the helper crashed")
		}
		key, err := x.imageTextKey(x.descImageFile(name))
		if err != nil {
			return err
		}
		kept := *r
		kept.Scaled = from == "-"
		b, _ := json.Marshal(kept)
		if err := writeCacheFile(key, b); err != nil {
			return err
		}
		line(task + " " + ImageTextFound)
	}
	return nil
}

func (x *textApp) install(t *testing.T) {
	t.Helper()
	if _, err := x.InstallImageText(nil); err != nil {
		t.Fatal(err)
	}
	x.runs, x.got = nil, nil
}

func textResult(sure float64, lines ...string) *imgtext.Result {
	r := &imgtext.Result{W: 64, H: 32}
	for i, l := range lines {
		r.Lines = append(r.Lines, imgtext.Line{W: 10, H: 5, Y: 6 * i, Text: l, Sure: sure, Par: i})
	}
	return r
}

// picture serves a picture of its own content and returns its address.
func (x *textApp) picture(t *testing.T, name string, w int) string {
	t.Helper()
	x.mu.Lock()
	defer x.mu.Unlock()
	x.files["/ugc/"+name+"/"] = encodePNG(t, w, 32)
	return "https://images.steamusercontent.com/ugc/" + name + "/"
}

func (x *textApp) read(t *testing.T, urls ...string) map[string]ImageText {
	t.Helper()
	out := map[string]ImageText{}
	if err := x.ReadImageTexts(t.Context(), urls, func(r ImageText) { out[r.URL] = r }); err != nil {
		t.Fatal(err)
	}
	return out
}

// 16 §4.3: the reader is downloaded only when asked for, each file is checked against its
// pinned size and SHA-256, only the needed part of an archive is fetched, and a file that
// is already right is not fetched again.
func TestRule164ImageTextInstall(t *testing.T) {
	x := imageTextApp(t)
	if x.ImageTextReady() || !x.ImageTextAvailable() {
		t.Fatal("ready before the download, or not offered")
	}
	offer := x.OfferImageText()
	want := x.ImageTextFiles[0].Packed + 18
	if offer.Bytes != want || !slices.Equal(offer.Hosts, []string{"one.invalid", "two.invalid"}) {
		t.Fatalf("offer %+v, want %d bytes", offer, want)
	}
	if err := x.ReadImageTexts(t.Context(), []string{steamPicture}, nil); !errors.Is(err, ErrNoImageText) || len(x.got) != 0 {
		t.Fatalf("reading without it: %v, downloads %v", err, x.got)
	}
	var last, total int64
	dir, err := x.InstallImageText(func(done, all int64) { last, total = done, all })
	if err != nil || dir != offer.Dir || last != want || total != want {
		t.Fatalf("%s %v, progress %d of %d", dir, err, last, total)
	}
	if !x.ImageTextReady() || len(x.got) != 3 || len(x.runs) != 1 {
		t.Fatalf("ready %v, downloads %v, runs %v", x.ImageTextReady(), x.got, x.runs)
	}
	for _, f := range x.ImageTextFiles {
		if !fileHas(filepath.Join(dir, f.Name), f) {
			t.Errorf("%s is not the pinned file", f.Name)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	// one damaged file: only that one comes again
	os.WriteFile(filepath.Join(dir, imgtext.DetFile), []byte("DETECTOR"), 0o600)
	x.got = nil
	if _, err := x.InstallImageText(nil); err != nil || len(x.got) != 1 || !strings.HasSuffix(x.got[0], "/det") {
		t.Fatalf("repair: %v, downloads %v", err, x.got)
	}
	if err := x.RemoveDep(deps.ImageText); err != nil || x.ImageTextReady() {
		t.Fatalf("remove: %v, ready %v", err, x.ImageTextReady())
	}
}

// 16 §4.3: a source that is down, serves other bytes or ignores ranges does not stop the
// download while another works; none working leaves nothing installed.
func TestRule164ImageTextSources(t *testing.T) {
	for _, c := range []struct {
		one, two string
		ok       bool
	}{{"down", "", true}, {"", "down", true}, {"wrong", "", true}, {"whole", "down", true}, {"down", "down", false}, {"wrong", "wrong", false}} {
		t.Run(c.one+"/"+c.two, func(t *testing.T) {
			x := imageTextApp(t)
			x.broken["one.invalid"], x.broken["two.invalid"] = c.one, c.two
			if _, err := x.InstallImageText(nil); (err == nil) != c.ok || x.ImageTextReady() != c.ok {
				t.Fatalf("%v, ready %v", err, x.ImageTextReady())
			}
		})
	}
}

// 16 §4.3: a reader that does not start on this computer is not left as installed.
func TestRule164ImageTextDoesNotStart(t *testing.T) {
	x := imageTextApp(t)
	x.checks = errors.New("missing entry point")
	if _, err := x.InstallImageText(nil); err == nil || !strings.Contains(err.Error(), "missing entry point") || x.ImageTextReady() {
		t.Fatalf("%v, ready %v", err, x.ImageTextReady())
	}
}

// 16 §4.3: results are kept by the picture's content: the same picture at another address is
// not read again, and a new reader version reads anew.
func TestRule164ImageTextKept(t *testing.T) {
	x := imageTextApp(t)
	x.install(t)
	x.say = func(string) *imgtext.Result { return textResult(.97, "Tomb maker", "Needs stone") }
	a, b := x.picture(t, "a", 64), x.picture(t, "b", 64)
	if k := x.KeptImageTexts([]string{a}); len(k) != 0 {
		t.Fatalf("known before reading: %v", k)
	}
	got := x.read(t, a)[a]
	if got.State != ImageTextFound || got.Text() != "Tomb maker\nNeeds stone" {
		t.Fatalf("%+v", got)
	}
	if got := x.read(t, b)[b]; got.State != ImageTextFound || len(x.runs) != 1 {
		t.Fatalf("same content: %+v, %d runs", got, len(x.runs))
	}
	if k := x.KeptImageTexts([]string{a, b, "https://images.steamusercontent.com/ugc/other/"}); len(k) != 2 || len(x.runs) != 1 {
		t.Fatalf("kept %v, %d runs", k, len(x.runs))
	}
}

// 16 §4.3: what each picture says: text, none, letters not to be trusted, a failed reading,
// a picture that did not load. One bad picture does not stop the others, and only it is
// tried again.
func TestRule164ImageTextStates(t *testing.T) {
	x := imageTextApp(t)
	x.install(t)
	urls := map[string]string{}
	says := map[string]*imgtext.Result{
		"text": textResult(.95, "Quiet vault"), "none": textResult(0), "guess": textResult(.7, "a guess at Korean"),
		"stroke": textResult(.6, "l"), "script": {W: 64, H: 32, Unread: 2}, "crash": nil,
	}
	names := map[string]*imgtext.Result{}
	all := []string{"https://images.steamusercontent.com/ugc/gone/"}
	for i, k := range []string{"text", "crash", "none", "guess", "stroke", "script"} {
		u := x.picture(t, k, 40+i)
		urls[k] = u
		p, _ := x.descImagePath(u)
		names[filepath.Base(p)] = says[k]
		all = append(all, u)
	}
	x.say = func(n string) *imgtext.Result { return names[n] }
	got := x.read(t, all...)
	for k, want := range map[string]string{"text": ImageTextFound, "crash": ImageTextFailed, "none": ImageTextNone, "guess": ImageTextUnclear, "stroke": ImageTextNone, "script": ImageTextUnclear} {
		if s := got[urls[k]].State; s != want {
			t.Errorf("%s: %q, want %q", k, s, want)
		}
		if want != ImageTextFound && len(got[urls[k]].Lines) > 0 {
			t.Errorf("%s shows letters that are not trusted", k)
		}
	}
	if s := got[all[0]].State; s != ImageTextNoImage || len(got) != 7 {
		t.Errorf("missing picture: %q; %d results", s, len(got))
	}
	p, _ := x.descImagePath(urls["crash"])
	names[filepath.Base(p)] = textResult(.95, "now")
	x.runs = nil
	if got := x.read(t, all...); got[urls["crash"]].State != ImageTextFound || len(x.runs) != 1 || len(x.runs[0]) != 1 {
		t.Errorf("again: %q, runs %v", got[urls["crash"]].State, x.runs)
	}
}

// 16 §4.3: a picture over the time limit is failed and the next one is read; the player's
// stop ends everything and keeps what was read.
func TestRule164ImageTextTimeAndStop(t *testing.T) {
	x := imageTextApp(t)
	x.install(t)
	x.ImageTextLimit = 300 * time.Millisecond
	slow, good := x.picture(t, "slow", 50), x.picture(t, "good", 51)
	hang := make(chan struct{})
	p, _ := x.descImagePath(slow)
	inner := x.ImageTextRunner
	x.ImageTextRunner = func(ctx context.Context, args []string, line func(string)) error {
		if args[0] == filepath.Base(p) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-hang:
			}
		}
		return inner(ctx, args, line)
	}
	x.say = func(string) *imgtext.Result { return textResult(.95, "read") }
	got := x.read(t, slow, good)
	if got[slow].State != ImageTextFailed || got[good].State != ImageTextFound {
		t.Fatalf("%q, %q", got[slow].State, got[good].State)
	}
	x.ImageTextLimit = time.Minute
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, cancel)
	n := 0
	if err := x.ReadImageTexts(ctx, []string{good, slow}, func(ImageText) { n++ }); !errors.Is(err, context.Canceled) || n > 1 {
		t.Fatalf("stopped: %v after %d", err, n)
	}
	if k := x.KeptImageTexts([]string{good, slow}); len(k) != 1 {
		t.Fatalf("kept after the stop: %v", k)
	}
}

// The helper takes only names of cached pictures, never a path.
func TestImageTextWorkerNames(t *testing.T) {
	x := imageTextApp(t)
	for _, n := range []string{"../../secret.png", `C:\secret.png`, "x.png", "", "0123456789abcdef0123.png/../secret", "0123456789abcdef0123.png/originals-1/../2"} {
		if err := x.storeImageText(nil, n); err == nil {
			t.Errorf("%q was read", n)
		}
	}
}

func TestDescImageURLs(t *testing.T) {
	a, b := "https://images.steamusercontent.com/a", "https://images.steamusercontent.com/b"
	got := DescImageURLs("x [img]"+a+"[/img] [img]"+b+"[/img]", "[img]"+a+"[/img]")
	if !slices.Equal(got, []string{a, b}) {
		t.Fatalf("%v", got)
	}
}

// wide is a picture wider than the cache keeps them; its cached copy is made, as the page
// does before anything is read.
func (x *textApp) wide(t *testing.T, name string, w, h int) string {
	t.Helper()
	u := "https://images.steamusercontent.com/ugc/" + name + "/"
	x.files["/ugc/"+name+"/"] = encodePNG(t, w, h)
	if _, got, _, err := x.DescImage(u); err != nil || got != min(w, DescImageMaxWidth) {
		t.Fatalf("cached copy %d wide, %v", got, err)
	}
	x.pics = 0
	return u
}

func (x *textApp) leftovers(t *testing.T) {
	t.Helper()
	if left, _ := filepath.Glob(filepath.Join(x.cacheDir("image-text"), originalsPrefix+"*")); len(left) > 0 {
		t.Errorf("originals left: %v", left)
	}
}

// 16 §4.3: a picture the cache holds scaled down is read from its original, downloaded for
// the reading only; the cache and the page keep the small copy. One the cache holds in full
// size is not downloaded again, and nothing is once the result is there.
func TestRule164ImageTextOriginal(t *testing.T) {
	x := imageTextApp(t)
	x.install(t)
	x.say = func(string) *imgtext.Result {
		return &imgtext.Result{W: 1440, H: 600, Lines: textResult(.97, "Tomb maker").Lines}
	}
	big, exact, small := x.wide(t, "big", 1440, 600), x.wide(t, "exact", 720, 300), x.wide(t, "small", 300, 100)
	png, _ := x.descImagePath(big)
	before, _ := os.ReadFile(png)
	got := x.read(t, big, exact, small)
	if x.pics != 2 || len(x.given) != 1 || x.given[0] != string(x.files["/ugc/big/"]) {
		t.Fatalf("%d downloads, %d originals read", x.pics, len(x.given))
	}
	for _, u := range []string{big, exact, small} {
		if got[u].State != ImageTextFound || got[u].Scaled {
			t.Errorf("%s: %+v", u, got[u])
		}
	}
	if got[big].W != 1440 {
		t.Errorf("boxes in a picture %d wide", got[big].W)
	}
	if after, _ := os.ReadFile(png); !bytes.Equal(before, after) {
		t.Error("the cached picture changed")
	}
	x.leftovers(t)
	x.pics, x.runs = 0, nil
	x.read(t, big, exact, small)
	if k := x.KeptImageTexts([]string{big, exact, small}); len(k) != 3 || x.pics != 0 || len(x.runs) != 0 {
		t.Errorf("again: %d kept, %d downloads, runs %v", len(k), x.pics, x.runs)
	}
}

// 16 §4.3: without the original (offline, downloads off, another picture at its address) the
// scaled copy is read and kept as provisional: it shows, looking at it asks nothing of the
// network, a later reading tries the original again, and only the original's result is final.
func TestRule164ImageTextProvisional(t *testing.T) {
	for name, c := range map[string]struct{ breaks, mends func(*textApp) }{
		"offline":         {func(x *textApp) { x.off = true }, func(x *textApp) { x.off = false }},
		"downloads off":   {func(x *textApp) { x.Store.SetMeta("cfg:workshop.images", "off") }, func(x *textApp) { x.Store.SetMeta("cfg:workshop.images", "on") }},
		"another picture": {func(x *textApp) { x.files["/ugc/big/"] = x.files["/ugc/other/"] }, func(x *textApp) { x.files["/ugc/big/"] = x.files["/ugc/keep/"] }},
		"too large":       {func(x *textApp) { x.files["/ugc/big/"] = make([]byte, descImageMaxBytes+1) }, func(x *textApp) { x.files["/ugc/big/"] = x.files["/ugc/keep/"] }},
	} {
		t.Run(name, func(t *testing.T) {
			x := imageTextApp(t)
			x.install(t)
			x.say = func(string) *imgtext.Result { return textResult(.95, "Tomb maker") }
			big := x.wide(t, "big", 1440, 600)
			x.files["/ugc/keep/"], x.files["/ugc/other/"] = x.files["/ugc/big/"], encodePNG(t, 900, 900)
			c.breaks(x)
			if got := x.read(t, big)[big]; got.State != ImageTextFound || !got.Scaled || len(x.given) != 0 {
				t.Fatalf("without the original: %+v, %d originals", got, len(x.given))
			}
			x.pics, x.runs = 0, nil
			if k := x.KeptImageTexts([]string{big}); len(k) != 1 || !k[0].Scaled || x.pics != 0 {
				t.Fatalf("kept %+v, %d downloads", k, x.pics)
			}
			if got := x.read(t, big)[big]; !got.Scaled || len(x.runs) != 0 {
				t.Fatalf("still without it, the copy was read again: %+v, runs %v", got, x.runs)
			}
			c.mends(x)
			if got := x.read(t, big)[big]; got.Scaled || len(x.given) != 1 {
				t.Fatalf("with the original: %+v, %d originals", got, len(x.given))
			}
			x.leftovers(t)
		})
	}
}

// 16 §4.3: an original this computer cannot read (time, memory, a broken file) falls back to
// the copy; a stop takes the downloaded originals away.
func TestRule164ImageTextOriginalTooMuch(t *testing.T) {
	x := imageTextApp(t)
	x.install(t)
	big := x.wide(t, "big", 1440, 600)
	x.say = func(task string) *imgtext.Result {
		if !strings.HasSuffix(task, noOriginal) {
			return nil
		}
		return textResult(.95, "Tomb maker")
	}
	if got := x.read(t, big)[big]; got.State != ImageTextFound || !got.Scaled {
		t.Fatalf("%+v", got)
	}
	x.leftovers(t)
	ctx, cancel := context.WithCancel(t.Context())
	x.say = func(string) *imgtext.Result { cancel(); return nil }
	if err := x.ReadImageTexts(ctx, []string{big}, func(ImageText) {}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	x.leftovers(t)
}

// A folder of originals that a killed process left goes after a day; a fresh one may belong
// to another process.
func TestImageTextOldOriginals(t *testing.T) {
	x := imageTextApp(t)
	old, err := x.originalsDir()
	if err != nil {
		t.Fatal(err)
	}
	fresh, _ := x.originalsDir()
	past := time.Now().Add(-25 * time.Hour)
	os.Chtimes(old, past, past)
	now, _ := x.originalsDir()
	for dir, want := range map[string]bool{old: false, fresh: true, now: true} {
		if _, err := os.Stat(dir); (err == nil) != want {
			t.Errorf("%s there: %v, want %v", filepath.Base(dir), err == nil, want)
		}
	}
}

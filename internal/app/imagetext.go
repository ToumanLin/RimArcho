package app

import (
	"bufio"
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/bbcode"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/imgtext"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// The text in description images (16 §4.3): read on this computer, only when the player
// asks, by a helper process of this program. The reader is an on-demand tool (deps
// "image-text") and its results are kept by the picture's content.

// States of one picture.
const (
	ImageTextFound   = "text"
	ImageTextNone    = "none"    // read; no text in it
	ImageTextUnclear = "unclear" // what came out is not trustworthy: a script the model does not know
	ImageTextFailed  = "failed"  // the reader failed or took too long
	ImageTextNoImage = "noimage" // the picture could not be loaded
)

// ImageText is what was read in one picture.
type ImageText struct {
	URL   string
	State string
	imgtext.Result
}

// ErrNoImageText: the reader is not installed.
var ErrNoImageText = errors.New("the image text reader is not installed")

const (
	// imageTextLimit is the longest one picture may take before its reader is ended; the
	// densest of 60 real pictures took 6 s on a fast computer.
	imageTextLimit = 60 * time.Second
	// imageTextSure: below this mean confidence the letters are guesses. On real pictures
	// readable text scored 0.90 and more, Korean and Russian read as Chinese 0.64 to 0.86.
	imageTextSure = .88
	// imageTextMost bounds one request.
	imageTextMost = 300
)

func (a *App) imageTextFiles() []imgtext.File {
	if a.ImageTextFiles != nil {
		return a.ImageTextFiles
	}
	if !imageTextSystem() {
		return nil
	}
	return imgtext.Files(runtime.GOOS + "/" + runtime.GOARCH)
}

// ImageTextReady reports whether the reader is installed.
func (a *App) ImageTextReady() bool { return a.Deps().Status(deps.ImageText).OK }

// ImageTextAvailable reports whether this system has a reader to install.
func (a *App) ImageTextAvailable() bool { return len(a.imageTextFiles()) > 0 }

// ImageTextOffer says what installing the reader downloads; Hosts are the sites it may use.
type ImageTextOffer struct {
	Bytes int64
	Dir   string
	Hosts []string
}

// OfferImageText describes the download for the player to agree to.
func (a *App) OfferImageText() ImageTextOffer {
	o := ImageTextOffer{Dir: a.Deps().Status(deps.ImageText).Dir}
	for _, f := range a.imageTextFiles() {
		o.Bytes += f.Download()
		for _, s := range f.URLs {
			if u, err := url.Parse(s); err == nil && !slices.Contains(o.Hosts, u.Hostname()) {
				o.Hosts = append(o.Hosts, u.Hostname())
			}
		}
	}
	return o
}

// InstallImageText downloads the reader into RimArcho's own folder and starts it once. A
// file already there with the right bytes is kept, so an interrupted download goes on.
func (a *App) InstallImageText(progress func(done, total int64)) (string, error) {
	files := a.imageTextFiles()
	if len(files) == 0 {
		return "", errors.New(deps.ImageTextMissing)
	}
	dir := a.Deps().Status(deps.ImageText).Dir
	unlock := accounts.Lock(dir)
	defer unlock()
	if err := toolIdle(deps.ImageText, dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	var before, total int64
	for _, f := range files {
		total += f.Download()
	}
	for _, f := range files {
		to := filepath.Join(dir, f.Name)
		if !fileHas(to, f) {
			if err := a.fetchImageTextFile(f, to, func(n int64) {
				if progress != nil {
					progress(before+n, total)
				}
			}); err != nil {
				return "", err
			}
		}
		before += f.Download()
	}
	if err := a.runImageText(a.subscriptionContext(), []string{"--check"}, func(string) {}); err != nil {
		os.RemoveAll(dir) // a copy that does not start here is not left as installed
		return "", fmt.Errorf("the image text reader does not start on this system: %w", err)
	}
	return dir, nil
}

func fileHas(path string, f imgtext.File) bool {
	r, err := os.Open(path)
	if err != nil {
		return false
	}
	defer r.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(r, f.Size+1))
	return err == nil && n == f.Size && hex.EncodeToString(h.Sum(nil)) == f.SHA256
}

// fetchImageTextFile downloads one file, trying its sources in the order they answered.
func (a *App) fetchImageTextFile(f imgtext.File, to string, progress func(int64)) error {
	var errs []error
	for _, src := range a.answering(f) {
		err := a.fetchImageTextFrom(src, f, to, progress)
		if err == nil {
			return nil
		}
		errs = append(errs, err)
	}
	return fmt.Errorf("no download source worked: %w", errors.Join(errs...))
}

// answering orders a file's sources by who answers a one-byte request first; those that did
// not answer come last. From mainland China that is a source there, elsewhere the original.
func (a *App) answering(f imgtext.File) []string {
	if len(f.URLs) < 2 {
		return f.URLs
	}
	ctx, cancel := context.WithTimeout(a.subscriptionContext(), 8*time.Second)
	defer cancel()
	ok := make(chan string, len(f.URLs))
	for _, u := range f.URLs {
		go func() {
			got := ""
			if resp, err := a.rangeGet(ctx, u, f.Off, 1); err == nil {
				resp.Body.Close()
				if resp.StatusCode == http.StatusPartialContent || resp.StatusCode == http.StatusOK {
					got = u
				}
			}
			ok <- got
		}()
	}
	out := []string{}
	for range f.URLs {
		if u := <-ok; u != "" {
			out = append(out, u)
			break // the first is enough; the rest keep their written order
		}
	}
	for _, u := range f.URLs {
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

func (a *App) rangeGet(ctx context.Context, src string, off, n int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", src, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, off+n-1))
	return a.steadyDo(req)
}

func (a *App) fetchImageTextFrom(src string, f imgtext.File, to string, progress func(int64)) error {
	n := f.Download()
	resp, err := a.rangeGet(a.subscriptionContext(), src, f.Off, n)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body := io.Reader(resp.Body)
	switch resp.StatusCode {
	case http.StatusPartialContent:
	case http.StatusOK: // the whole archive: skip to the part
		if _, err := io.CopyN(io.Discard, body, f.Off); err != nil {
			return err
		}
	default:
		return errors.New(resp.Status)
	}
	progress(0)
	body = io.TeeReader(io.LimitReader(body, n), &downloadCounter{progress: func(done, _ int64) { progress(done) }})
	if f.Packed > 0 {
		z := flate.NewReader(body)
		defer z.Close()
		body = z
	}
	tmp, err := os.CreateTemp(filepath.Dir(to), f.Name+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(body, f.Size+1))
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if size != f.Size || hex.EncodeToString(h.Sum(nil)) != f.SHA256 {
		return errors.New("not the file RimArcho expects")
	}
	return os.Rename(tmp.Name(), to)
}

// DescImageURLs are the pictures of a description's texts, in order, each once.
func DescImageURLs(texts ...string) []string {
	var out []string
	for _, t := range texts {
		for _, b := range bbcode.Parse(t) {
			if b.Kind == bbcode.Image && !slices.Contains(out, b.URL) {
				out = append(out, b.URL)
			}
		}
	}
	return out
}

// imageTextKey is the cache name of a picture's text: its content and the reader's version.
func (a *App) imageTextKey(png string) (string, error) {
	f, err := os.Open(png)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	io.WriteString(h, imgtext.Version+"\n")
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return filepath.Join(a.cacheDir("image-text"), hex.EncodeToString(h.Sum(nil))+".json"), nil
}

func (a *App) keptImageText(png string) (*imgtext.Result, bool) {
	key, err := a.imageTextKey(png)
	if err != nil {
		return nil, false
	}
	b, err := os.ReadFile(key)
	if err != nil {
		return nil, false
	}
	r := &imgtext.Result{}
	if json.Unmarshal(b, r) != nil || r.W < 1 || r.H < 1 {
		return nil, false
	}
	return r, true
}

func imageTextOf(u string, r *imgtext.Result) ImageText {
	t := ImageText{URL: u, State: ImageTextFound, Result: *r}
	sum, n := 0., 0.
	for _, l := range r.Lines {
		k := float64(len([]rune(l.Text)))
		sum, n = sum+k*l.Sure, n+k
	}
	switch {
	case n == 0 && r.Unread > 0:
		t.State = ImageTextUnclear
	case n == 0, n < 4 && sum/n < imageTextSure && r.Unread == 0: // a stroke in the artwork
		t.State, t.Lines = ImageTextNone, nil
	case sum/n < imageTextSure:
		t.State, t.Lines = ImageTextUnclear, nil
	}
	return t
}

// KeptImageTexts are the pictures among urls whose text was read before: nothing is read,
// downloaded or started. One with Scaled set can be read better once its original is there.
func (a *App) KeptImageTexts(urls []string) []ImageText {
	var out []ImageText
	for _, u := range urls {
		if png, ok := a.descImagePath(u); ok {
			if r, ok := a.keptImageText(png); ok {
				out = append(out, imageTextOf(u, r))
			}
		}
	}
	return out
}

// imageTextTurn: one reader at a time in this process.
var imageTextTurn = make(chan struct{}, 1)

// ReadImageTexts reads the text of every picture of urls and passes each to done as it
// ends. A picture that fails does not end the others; ctx does, with its error.
func (a *App) ReadImageTexts(ctx context.Context, urls []string, done func(ImageText)) error {
	if len(urls) > imageTextMost {
		urls = urls[:imageTextMost]
	}
	if !a.ImageTextReady() {
		return ErrNoImageText
	}
	select {
	case imageTextTurn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-imageTextTurn }()
	// The pictures load while the reader works, which takes those that are ready together:
	// one process for several pictures loads the models once.
	ctx, stop := context.WithCancel(netcfg.WithPriority(ctx, netcfg.PriorityVisible))
	originals, err := a.originalsDir()
	if err != nil {
		stop()
		return err
	}
	ready := make(chan loadedImage, imageTextBatch)
	loaded := make(chan struct{})
	defer func() {
		stop()
		<-loaded
		os.RemoveAll(originals)
	}()
	go func() {
		defer close(loaded)
		defer close(ready)
		for _, u := range urls {
			im := a.loadForText(ctx, u, originals)
			select {
			case ready <- im:
			case <-ctx.Done():
				return
			}
		}
	}()
	for {
		batch := nextImages(ready)
		if len(batch) == 0 || ctx.Err() != nil {
			return ctx.Err()
		}
		if err := a.readImageBatch(ctx, batch, done); err != nil {
			return err
		}
	}
}

// loadedImage is a picture on its way to the reader; name is "" when it did not load. task
// is what the helper gets: the name, and for a picture that was scaled down for the cache
// also where its original is, or noOriginal.
type loadedImage struct{ url, name, task string }

const (
	originalsPrefix = "originals-"
	noOriginal      = "/-"
)

// originalsDir is a new folder for the originals of one reading, which removes it again.
// One that a killed process left goes after a day.
func (a *App) originalsDir() (string, error) {
	dir := a.cacheDir("image-text")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	old, _ := filepath.Glob(filepath.Join(dir, originalsPrefix+"*"))
	for _, d := range old {
		if fi, err := os.Stat(d); err == nil && time.Since(fi.ModTime()) > 24*time.Hour {
			os.RemoveAll(d)
		}
	}
	return os.MkdirTemp(dir, originalsPrefix)
}

// loadForText gets a picture's cached copy, and its original when that copy was scaled down
// and nothing final is known of it. The cache keeps only the copy.
func (a *App) loadForText(ctx context.Context, u, originals string) loadedImage {
	im := loadedImage{url: u}
	png, w, h, err := a.DescImageContext(ctx, u)
	if err != nil {
		return im
	}
	im.name = filepath.Base(png)
	im.task = im.name
	if w < DescImageMaxWidth {
		return im
	}
	if r, ok := a.keptImageText(png); ok && !r.Scaled {
		return im
	}
	switch full, err := a.fetchOriginal(ctx, u, w, h, filepath.Join(originals, im.name)); {
	case err != nil:
		im.task += noOriginal
	case full:
		im.task += "/" + filepath.Base(originals)
	}
	return im
}

// fetchOriginal stores the file behind u at to when it is larger than the cached copy of
// w×h; false without an error means the copy has its full size.
func (a *App) fetchOriginal(ctx context.Context, rawURL string, w, h int, to string) (bool, error) {
	if !a.WorkshopImages() {
		return false, errors.New("image downloads are off (workshop.images)")
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || !validImageURL(u) {
		return false, errors.New("not an http(s) image")
	}
	body, invalid, err := a.fetchImage(ctx, u)
	if err != nil {
		return false, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		invalid()
		return false, err
	}
	if !readableSize(cfg) {
		return false, errImageSize
	}
	// Another shape is another picture (replaced since, or a host's "not found"): its lines
	// would not lie on the one shown.
	if d := cfg.Height*w/cfg.Width - h; cfg.Width < w || d < -1 || d > 1 {
		return false, errors.New("the picture at this address has changed")
	}
	if cfg.Width == w {
		return false, nil
	}
	return true, os.WriteFile(to, body, 0o600)
}

func readableSize(c image.Config) bool {
	return c.Width >= 1 && c.Height >= 1 && c.Width <= int(imgtext.MaxPixels)/c.Height && max(c.Width, c.Height) <= imgtext.MaxSide
}

// imageTextBatch is how many pictures one helper process reads at most.
const imageTextBatch = 12

// nextImages waits for a picture and takes the others that are ready too.
func nextImages(ready <-chan loadedImage) []loadedImage {
	im, ok := <-ready
	if !ok {
		return nil
	}
	out := []loadedImage{im}
	for len(out) < imageTextBatch {
		select {
		case im, ok := <-ready:
			if !ok {
				return out
			}
			out = append(out, im)
		default:
			return out
		}
	}
	return out
}

func (a *App) readImageBatch(ctx context.Context, batch []loadedImage, done func(ImageText)) error {
	waiting := map[string][]string{} // a picture to read → its addresses
	var tasks, again []string
	for _, im := range batch {
		if im.name == "" {
			done(ImageText{URL: im.url, State: ImageTextNoImage})
		} else if r, ok := a.keptImageText(a.descImageFile(im.name)); ok && (!r.Scaled || strings.HasSuffix(im.task, noOriginal)) {
			done(imageTextOf(im.url, r))
		} else {
			if waiting[im.name] == nil {
				tasks = append(tasks, im.task)
			}
			waiting[im.name] = append(waiting[im.name], im.url)
		}
	}
	finish := func(name, state string) {
		r, ok := a.keptImageText(a.descImageFile(name))
		for _, u := range waiting[name] {
			if state == ImageTextFound && ok {
				done(imageTextOf(u, r))
			} else {
				done(ImageText{URL: u, State: ImageTextFailed})
			}
		}
	}
	err := a.readImageFiles(ctx, tasks, func(task, state string) {
		name, original, _ := strings.Cut(task, "/")
		if strings.HasPrefix(original, originalsPrefix) {
			os.Remove(filepath.Join(a.cacheDir("image-text"), original, name))
			if state == ImageTextFailed { // too much for this computer: the copy may do
				again = append(again, name+noOriginal)
				return
			}
		}
		finish(name, state)
	})
	if err != nil || len(again) == 0 {
		return err
	}
	return a.readImageFiles(ctx, again, func(task, state string) {
		name, _, _ := strings.Cut(task, "/")
		finish(name, state)
	})
}

// readImageFiles runs the reader over cached pictures. One that ends it (a crash, the time
// limit) is failed and a new process goes on after it.
func (a *App) readImageFiles(ctx context.Context, names []string, done func(name, state string)) error {
	limit := imageTextLimit
	if a.ImageTextLimit > 0 {
		limit = a.ImageTextLimit
	}
	for len(names) > 0 {
		run, cancel := context.WithCancel(ctx)
		clock := time.AfterFunc(limit, cancel) // not scheduled: ends one picture's reader
		// a reader that ends early leaves a picture without a report: that one is failed below
		_ = a.runImageText(run, names, func(line string) {
			name, state, _ := strings.Cut(line, " ")
			if len(names) == 0 || name != names[0] || state != ImageTextFound && state != ImageTextFailed {
				return
			}
			clock.Reset(limit)
			names = names[1:]
			done(name, state)
		})
		clock.Stop()
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(names) > 0 {
			name := names[0]
			names = names[1:]
			done(name, ImageTextFailed)
		}
	}
	return nil
}

// imageTextLine is how the helper reports a picture, after "progress: ".
const imageTextLine = "image-text "

// runImageText runs `archo image-text <args>` as a helper process and passes on its report
// lines. It ends with ctx, and with this process.
func (a *App) runImageText(ctx context.Context, args []string, line func(string)) error {
	if a.ImageTextRunner != nil {
		return a.ImageTextRunner(ctx, args, line)
	}
	exe, err := savesIndexExe("")
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, exe, append([]string{"image-text"}, args...)...)
	cmd.Env = append(ChildEnv(a.Home), imageTextEnv(runtime.GOOS)...)
	hideWindow(cmd)
	tieChildBeforeStart(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	tieChild(cmd.Process.Pid)
	why := ""
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if r, ok := strings.CutPrefix(l, "progress: "+imageTextLine); ok {
			line(r)
		} else if e, ok := strings.CutPrefix(l, "error: "); ok && why == "" {
			why = e
		}
	}
	if err := cmd.Wait(); err != nil {
		if why != "" {
			return errors.New(why)
		}
		return err
	}
	return nil
}

// imageTextEnv makes the system's allocator give the runtime's large buffers back at once.
// Without it eight pictures grew the helper to 1.5 GB on Linux and 0.9 GB on macOS; with it
// to 280 and 490 MB (Windows: 300 MB by itself).
func imageTextEnv(system string) []string {
	switch system {
	case "linux":
		return []string{"MALLOC_MMAP_THRESHOLD_=65536"}
	case "darwin":
		return []string{"MallocLargeCache=0"}
	}
	return nil
}

var imageTask = regexp.MustCompile(`^([0-9a-f]{20}\.png)(?:/(-|originals-[0-9]+))?$`)

// ImageTextWorker is the helper: it reads the named pictures of the image cache (or their
// originals, see loadedImage), stores each result and reports it. check only loads the models.
func (a *App) ImageTextWorker(names []string, check bool, report func(string)) error {
	dir := a.Deps().Status(deps.ImageText).Dir
	r, err := imgtext.Open(dir, min(4, max(1, runtime.NumCPU()/2)))
	if err != nil {
		return err
	}
	defer r.Close()
	if check {
		_, err := r.Read(image.NewRGBA(image.Rect(0, 0, 64, 32)))
		return err
	}
	for _, name := range names {
		state := ImageTextFound
		if err := a.storeImageText(r, name); err != nil {
			state = ImageTextFailed
		}
		report(imageTextLine + name + " " + state)
	}
	return nil
}

func (a *App) storeImageText(r *imgtext.Reader, task string) error {
	m := imageTask.FindStringSubmatch(task)
	if m == nil {
		return fmt.Errorf("%q is not a cached picture", task)
	}
	png := a.descImageFile(m[1])
	key, err := a.imageTextKey(png)
	if err != nil {
		return err
	}
	if kept, ok := a.keptImageText(png); ok && (!kept.Scaled || m[2] == "-") {
		return nil // another process was faster
	}
	from := png
	if strings.HasPrefix(m[2], originalsPrefix) {
		from = filepath.Join(filepath.Dir(key), m[2], m[1])
	}
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return err
	}
	if !readableSize(cfg) {
		return errImageSize
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	im, _, err := image.Decode(f)
	if err != nil {
		return err
	}
	res, err := r.Read(im)
	if err != nil {
		return err
	}
	res.Scaled = m[2] == "-"
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	if err := writeCacheFile(key, b); err != nil {
		return err
	}
	trimMedia(filepath.Dir(key), ".json", key, 32<<20)
	return nil
}

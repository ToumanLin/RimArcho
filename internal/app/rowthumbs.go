package app

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Row pictures (16 §2.5, ui.thumbs, GitHub #20): a Mod's About/Preview.png as a small JPEG
// for the window's list and library rows. The slot is 40×24 CSS pixels; the file is made
// at the screen's scale: 40×24 at 100 %, 80×48 on a 150–200 % screen, so the page can crop
// it to the slot without blurring and holds no more pixels than it shows (a decoded 80×48
// picture is four times a 40×24 one, and WebView2 keeps the decoded pictures of the rows it
// drew). One full decode per picture and scale, then only the small file is read.

// RowThumbW, RowThumbH: the slot in CSS pixels; a picture covers it times its scale.
const RowThumbW, RowThumbH = 40, 24

// RowThumbCap bounds cache/rowthumbs. A picture is 2–4 KB, so a 6,500-Mod library fits
// about three times over; past it the least recently shown pictures go first.
var RowThumbCap int64 = 32 << 20

// rowThumbs keeps the folder's size between writes: one walk when the first picture is
// made, then each write adds to it, and a trim walks again.
var rowThumbs struct {
	sync.Mutex
	size  int64
	known bool
}

// PreviewRowOf returns the row picture of a Mod at scale 1 or 2, making it on first use. A
// request the page no longer waits for (ctx done) is dropped before its decode: scrolling
// past many rows must not queue a decode for each.
func (a *App) PreviewRowOf(ctx context.Context, t PreviewTarget, scale int) (string, error) {
	scale = min(max(scale, 1), 2)
	src := findPreview(t.about)
	if src == "" {
		return "", ErrNoPreview
	}
	st, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d", src, st.Size(), st.ModTime().UnixNano())))
	dir := a.cacheDir("rowthumbs")
	want := filepath.Join(dir, fmt.Sprintf("%s-%dx.jpg", hex.EncodeToString(h[:10]), scale))
	if fi, err := os.Stat(want); err == nil {
		touchRowThumb(want, fi.ModTime())
		return want, nil
	}
	bgMu.Lock() // one full-size decode at a time, shared with the backgrounds
	defer bgMu.Unlock()
	if _, err := os.Stat(want); err == nil {
		return want, nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f, err := os.Open(src)
	if err != nil {
		return "", err
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		f.Close()
		return "", fmt.Errorf("cannot read %s: %v", filepath.Base(src), err)
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > 40e6 {
		f.Close()
		return "", errors.New("image size out of range")
	}
	f.Seek(0, io.SeekStart)
	img, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %v", filepath.Base(src), err)
	}
	b := img.Bounds()
	// scale so both sides cover the slot: max(40s/W, 24s/H), never up
	w := RowThumbW * scale
	if hw := (RowThumbH*scale*b.Dx() + b.Dy() - 1) / b.Dy(); hw > w {
		w = hw
	}
	os.MkdirAll(dir, 0o755)
	if err := writeScaled(img, w, want); err != nil {
		return "", err
	}
	img = nil
	releaseSoon()
	if fi, err := os.Stat(want); err == nil {
		addRowThumb(dir, filepath.Base(want), fi.Size())
	}
	return want, nil
}

// touchRowThumb marks a picture as shown, at most once a day: eviction goes by this time.
func touchRowThumb(path string, mod time.Time) {
	if now := time.Now(); now.Sub(mod) > 24*time.Hour {
		os.Chtimes(path, now, now)
	}
}

func addRowThumb(dir, made string, n int64) {
	rowThumbs.Lock()
	defer rowThumbs.Unlock()
	if !rowThumbs.known {
		rowThumbs.size, rowThumbs.known = rowThumbsSize(dir), true
	} else {
		rowThumbs.size += n
	}
	if rowThumbs.size > RowThumbCap {
		rowThumbs.size = trimRowThumbs(dir, RowThumbCap*3/4, made)
	}
}

func rowThumbsSize(dir string) int64 {
	es, _ := os.ReadDir(dir)
	var n int64
	for _, e := range es {
		if fi, err := e.Info(); err == nil && !e.IsDir() {
			n += fi.Size()
		}
	}
	return n
}

// trimRowThumbs removes the least recently shown pictures until the folder holds at most
// keep bytes, and returns what it holds then; made, the picture just written, always stays.
// Temporary files of a killed write go too.
func trimRowThumbs(dir string, keep int64, made string) int64 {
	es, _ := os.ReadDir(dir)
	type file struct {
		name string
		size int64
		mod  time.Time
	}
	var fs []file
	var total int64
	for _, e := range es {
		fi, err := e.Info()
		if err != nil || e.IsDir() {
			continue
		}
		if strings.HasSuffix(e.Name(), ".tmp") && time.Since(fi.ModTime()) > time.Hour {
			os.Remove(filepath.Join(dir, e.Name()))
			continue
		}
		fs = append(fs, file{e.Name(), fi.Size(), fi.ModTime()})
		total += fi.Size()
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].mod.Before(fs[j].mod) })
	for _, f := range fs {
		if total <= keep {
			break
		}
		if f.name != made && os.Remove(filepath.Join(dir, f.name)) == nil {
			total -= f.size
		}
	}
	return total
}

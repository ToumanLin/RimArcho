package menubg

import (
	"archive/zip"
	"bufio"
	"compress/flate"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/woozymasta/bcn"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// The game's own textures, to compare a Mod's with (21 §2). They are only read, one at a
// time and in place: RimWorld 1.7 keeps them in Assets.zip (the game's and one per DLC), 1.6
// and earlier in Unity's resources.assets. No archive stays open between two reads, so an
// update of the game is never held up.

// maxGameTexture is the largest entry read for a comparison.
const maxGameTexture = maxMenuTexture

// Texture is one of the game's textures: where it is, not its pixels.
type Texture struct {
	Key  string // content path, lower case, without extension ("things/item/meal")
	From string // "Core" or the DLC's folder name; "" when the archive does not say (1.6)
	// Unread: the game has it, but not as a file of its own RimArcho can read.
	Unread bool

	file string // the archive
	// a zip entry
	name         string
	offset       int64
	packed, size int64
	method       uint16
	crc          uint32
	// a Unity object
	engine  string
	version uint32
	order   binary.ByteOrder
	object  *unityObject
}

// GameTextures are the game's textures among the paths asked for.
type GameTextures struct {
	Stamp string // of the archives they were found in (TextureStamp)
	ByKey map[string]*Texture
	// Problem says why an archive could not be read ("" none): its textures are missing.
	Problem string
}

// textureArchives are 1.7's archives with the content each belongs to; none before 1.7.
func textureArchives(game string) (files, from []string) {
	main := assetsZip(game)
	if st, err := os.Stat(main); err != nil || st.IsDir() {
		return nil, nil
	}
	files, from = []string{main}, []string{"Core"}
	dirs, _ := os.ReadDir(env.DataDir(game))
	for _, d := range dirs {
		p := filepath.Join(env.DataDir(game), d.Name(), "Assets.zip")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			files, from = append(files, p), append(from, d.Name())
		}
	}
	return files, from
}

// TextureStamp changes when the game's texture archives do; it reads no archive.
func TextureStamp(game string) string {
	stamp := Stamp(game)
	files, _ := textureArchives(game)
	for _, f := range files {
		stamp += "|" + fileStamp(f)
	}
	return stamp
}

// ReadGameTextures finds the game's textures whose path want accepts. It reads the
// archives' tables only, no texture.
func ReadGameTextures(ctx context.Context, game string, want func(key string) bool) (*GameTextures, error) {
	g := &GameTextures{Stamp: TextureStamp(game), ByKey: map[string]*Texture{}}
	files, from := textureArchives(game)
	var problems []error
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := g.zipTable(f, from[i], want); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", f, err))
		}
	}
	if len(files) == 0 {
		if err := g.unityTable(env.UnityDataDir(game), want); err != nil {
			problems = append(problems, err)
		}
	}
	if err := errors.Join(problems...); err != nil {
		g.Problem = err.Error()
	}
	return g, ctx.Err()
}

// archiveKey is the content path of an archive's entry: "Resources/Textures/<path>.png.dds.split"
// (the game) or "Textures/<path>.png.dds.split" (a DLC).
func archiveKey(name string) (string, bool) {
	n := strings.ToLower(strings.ReplaceAll(name, `\`, "/"))
	n, ok := strings.CutPrefix(strings.TrimPrefix(n, "resources/"), "textures/")
	if !ok {
		return "", false
	}
	n = strings.TrimSuffix(strings.TrimSuffix(n, ".split"), ".dds")
	switch e := path.Ext(n); e {
	case ".png", ".jpg", ".jpeg", ".psd", ".tga":
		n = strings.TrimSuffix(n, e)
	}
	return n, n != ""
}

func (g *GameTextures) zipTable(file, from string, want func(string) bool) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	registerZstd(&z.Reader)
	for _, f := range z.File {
		if strings.EqualFold(f.Name, "textures.info") {
			g.listed(f, from, want)
			continue
		}
		low := strings.ToLower(f.Name)
		key, ok := archiveKey(f.Name)
		if !ok || !want(key) || !strings.HasSuffix(low, ".dds") && !strings.HasSuffix(low, ".dds.split") {
			continue
		}
		t := &Texture{Key: key, From: from, file: file, name: f.Name, packed: int64(f.CompressedSize64), size: int64(f.UncompressedSize64), method: f.Method, crc: f.CRC32}
		if t.offset, err = f.DataOffset(); err != nil || f.Flags&1 != 0 {
			t.Unread = true
		}
		// a DLC's texture stands over the game's of the same path, as its content loads later
		g.ByKey[key] = t
	}
	return nil
}

// listed adds the textures that an archive's list names and that have no entry of their
// own: the game has them, RimArcho cannot show them.
func (g *GameTextures) listed(f *zip.File, from string, want func(string) bool) {
	r, err := f.Open()
	if err != nil {
		return
	}
	defer r.Close()
	sc := bufio.NewScanner(io.LimitReader(r, 64<<20))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		name, _, _ := strings.Cut(sc.Text(), "\t")
		if w := strings.Fields(name); len(w) > 0 {
			if key, ok := archiveKey(w[0]); ok && want(key) && g.ByKey[key] == nil {
				g.ByKey[key] = &Texture{Key: key, From: from, Unread: true}
			}
		}
	}
}

func (g *GameTextures) unityTable(root string, want func(string) bool) error {
	manager, err := openUnity(filepath.Join(root, "globalgamemanagers"))
	if err != nil {
		return err
	}
	defer manager.f.Close()
	paths, err := manager.resourcePaths()
	if err != nil {
		return err
	}
	u, err := openUnity(filepath.Join(root, "resources.assets"))
	if err != nil {
		return err
	}
	defer u.f.Close()
	for p, ptrs := range paths {
		key, ok := strings.CutPrefix(p, "textures/")
		if !ok || !want(key) {
			continue
		}
		for _, ptr := range ptrs {
			o, err := manager.resourceObject(u, ptr)
			if err != nil || o.class != 28 {
				continue // another kind of asset at the same path, or another file
			}
			g.ByKey[key] = &Texture{Key: key, file: u.f.Name(), name: p, engine: u.engine, version: u.version, order: u.order, object: &o}
			break
		}
	}
	return nil
}

// ID names the texture's content for a cache: another game version has another.
func (t *Texture) ID() string {
	if t.object != nil {
		return fmt.Sprintf("%s|%d|%d|%d", fileStamp(t.file), t.object.id, t.object.offset, t.object.size)
	}
	return fmt.Sprintf("%s|%s|%08x|%d", t.file, t.name, t.crc, t.size)
}

// Path is the texture's path as the game writes it, as a Mod's file would be named
// ("Textures/Things/Item/Meal.png").
func (t *Texture) Path() string {
	if t.name == "" {
		return "textures/" + t.Key
	}
	n := strings.ReplaceAll(t.name, `\\`, "/")
	for _, cut := range []string{".split", ".dds"} {
		if low := strings.ToLower(n); strings.HasSuffix(low, cut) {
			n = n[:len(n)-len(cut)]
		}
	}
	if top := "resources/"; strings.HasPrefix(strings.ToLower(n), top) {
		n = n[len(top):]
	}
	return n
}

// open calls use with the texture's header and rows; with head, only with the header.
func (t *Texture) open(ctx context.Context, head bool, use func(d *DDS) error) error {
	if t.Unread {
		return errors.New("the game's texture is not a file of its own")
	}
	f, err := os.Open(t.file)
	if err != nil {
		return err
	}
	defer f.Close()
	if t.object != nil {
		u := &unityFile{f: f, version: t.version, engine: t.engine, order: t.order}
		tex, err := u.texture(*t.object)
		if err != nil {
			return err
		}
		d, closer, err := u.textureReader(tex)
		if err != nil {
			return err
		}
		defer closer.Close()
		return use(d)
	}
	if t.size > maxGameTexture {
		return errors.New("oversized texture")
	}
	var r io.Reader = io.NewSectionReader(f, t.offset, t.packed)
	switch t.method {
	case zip.Store:
	case zip.Deflate:
		fr := flate.NewReader(r)
		defer fr.Close()
		r = fr
	case zstd.ZipMethodWinZip, zstd.ZipMethodPKWare:
		zr, err := zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
		if err != nil {
			return err
		}
		defer zr.Close()
		r = zr
	default:
		return fmt.Errorf("compression method %d", t.method)
	}
	r = contextReader{ctx, io.LimitReader(r, t.size)}
	var d *DDS
	if !head && strings.HasSuffix(strings.ToLower(t.name), ".split") {
		d, err = readSplitDDS(ctx, r, uint64(t.size))
	} else {
		d, err = ReadDDS(r)
	}
	if err != nil {
		return err
	}
	return use(d)
}

// Info reads the texture's size in pixels and its format ("BC7").
func (t *Texture) Info(ctx context.Context) (w, h int, format string, err error) {
	err = t.open(ctx, true, func(d *DDS) error {
		w, h, format = d.Width, d.Height, d.formatName()
		return nil
	})
	return w, h, format, err
}

func (d *DDS) formatName() string {
	switch {
	case d.blockSize == 0:
		return "RGBA32"
	case d.format == bcn.FormatBC1:
		return "BC1"
	case d.format == bcn.FormatBC3:
		return "BC3"
	case d.format == bcn.FormatBC4:
		return "BC4"
	}
	return "BC7"
}

// Decode reads the whole picture, upright and with its transparency.
func (t *Texture) Decode(ctx context.Context) (*image.NRGBA, error) {
	var img *image.NRGBA
	err := t.open(ctx, false, func(d *DDS) error {
		img = image.NewNRGBA(image.Rect(0, 0, d.Width, d.Height))
		return d.Rows(ctx, func(y int, rows *image.NRGBA) error {
			for yy := 0; yy < rows.Rect.Dy(); yy++ {
				to := y + yy
				if d.flip {
					to = d.Height - 1 - to
				}
				copy(img.Pix[to*img.Stride:][:d.Width*4], rows.Pix[yy*rows.Stride:])
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return img, nil
}

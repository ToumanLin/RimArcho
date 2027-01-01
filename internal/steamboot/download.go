package steamboot

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz/lzma"
	"io"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const maxFile = 200 << 20
const maxBlock = 4 << 20

func unzip(b []byte) ([]byte, error) {
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil || len(z.File) != 1 {
		return nil, errInvalid
	}
	f, e := z.File[0].Open()
	if e != nil {
		return nil, e
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxBlock))
}
func inflate(b []byte, size uint64) ([]byte, error) {
	if len(b) < 32 || size == 0 || size > maxBlock {
		return nil, errInvalid
	}
	switch string(b[:3]) {
	case "VZa":
		if le.Uint32(b[8:12]) > 16<<20 {
			return nil, errInvalid
		}
		h := append([]byte{}, b[7:12]...)
		h = le.AppendUint64(h, size)
		r, e := (lzma.ReaderConfig{DictCap: 16 << 20}).NewReader(io.MultiReader(bytes.NewReader(h), bytes.NewReader(b[12:len(b)-10])))
		if e != nil {
			return nil, e
		}
		return io.ReadAll(io.LimitReader(r, int64(size)))
	case "VSZ":
		r, e := zstd.NewReader(nil, zstd.WithDecoderMaxMemory(16<<20), zstd.WithDecoderConcurrency(1), zstd.WithDecodeAllCapLimit(true))
		if e != nil {
			return nil, e
		}
		defer r.Close()
		return r.DecodeAll(b[8:len(b)-15], make([]byte, 0, size))
	default:
		return unzip(b)
	}
}
func unpack(key, data []byte, c msg) ([]byte, error) {
	block, e := aes.NewCipher(key)
	if e != nil || len(data) < 32 || len(data)%16 != 0 {
		return nil, errInvalid
	}
	iv := make([]byte, 16)
	block.Decrypt(iv, data[:16])
	b := data[16:]
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(b, b)
	pad := int(b[len(b)-1])
	if pad < 1 || pad > 16 || !bytes.Equal(b[len(b)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		return nil, errInvalid
	}
	raw, e := inflate(b[:len(b)-pad], c.u(4))
	if e != nil {
		return nil, e
	}
	hash := sha1.Sum(raw)
	if uint64(len(raw)) != c.u(4) || !bytes.Equal(hash[:], c.get(1)) {
		return nil, errInvalid
	}
	return raw, nil
}
func get(ctx context.Context, host, path string) ([]byte, error) {
	ctx, stop := context.WithTimeout(ctx, 14*time.Second)
	defer stop()
	req, e := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/depot/294100/"+path, nil)
	if e != nil {
		return nil, e
	}
	cl := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, e := cl.Do(req)
	if e != nil {
		// Never put a manifest request code from the URL into a task or report.
		return nil, errors.New("Steam CDN request failed")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("Steam CDN HTTP %d", r.StatusCode)
	}
	return io.ReadAll(io.LimitReader(r.Body, maxBlock))
}

// Keep the original five candidates. Move hosts that failed in this
// download behind usable peers, without dropping the last fallback.
func (s source) candidates(offset int) []string {
	var first, last []string
	for i := 0; i < min(5, len(s.hosts)); i++ {
		h := s.hosts[(i+offset)%len(s.hosts)]
		if _, bad := s.failed.Load(h); bad {
			last = append(last, h)
		} else {
			first = append(first, h)
		}
	}
	return append(first, last...)
}

func (s source) read(ctx context.Context, path string, offset int) ([]byte, error) {
	if s.failed == nil {
		s.failed = &sync.Map{}
	}
	var err error
	for _, host := range s.candidates(offset) {
		label := "cdn"
		if localCDN(host) {
			label = "cncdn"
		}
		end := stage(ctx, label)
		b, e := get(ctx, host, path)
		end(e == nil)
		if e == nil {
			s.failed.Delete(host)
			return b, nil
		}
		s.failed.Store(host, true)
		err = e
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, err
}
func chunks(b []byte) ([]msg, error) {
	raw, e := unzip(b)
	if e != nil {
		return nil, e
	}
	if len(raw) < 8 || le.Uint32(raw) != 0x71f617d0 || le.Uint32(raw[4:]) > uint32(len(raw)-8) {
		return nil, errInvalid
	}
	var result []msg
	for _, file := range msg(raw[8 : 8+le.Uint32(raw[4:])]).fields(1) {
		if file.u(2) < 1<<20 {
			continue
		}
		if result != nil || file.u(2) > maxFile || file.u(3)&512 != 0 {
			return nil, errInvalid
		}
		result = file.fields(6)
		if len(result) == 0 || len(result) > 1024 {
			return nil, errInvalid
		}
		var total uint64
		for _, c := range result {
			if c.u(4) == 0 || c.u(4) > maxBlock || c.u(3) > maxFile || c.u(3)+c.u(4) > file.u(2) || len(c.get(1)) != 20 {
				return nil, errInvalid
			}
			total += c.u(4)
		}
		if total != file.u(2) {
			return nil, errInvalid
		}
	}
	if result == nil {
		return nil, errInvalid
	}
	return result, nil
}
func (s source) transfer(ctx context.Context, f *os.File, list []msg) error {
	return transferChunks(ctx, len(list), func(ctx context.Context, i, j int) error {
		c := list[j]
		b, e := s.block(ctx, c, i)
		if e != nil {
			return e
		}
		_, e = f.WriteAt(b, int64(c.u(3)))
		return e
	})
}
func (s source) block(ctx context.Context, c msg, i int) ([]byte, error) {
	miss := false
	if s.permit != "" && len(s.local) > 0 && ctx.Err() == nil {
		h := s.local[0]
		if _, bad := s.failed.Load(h); !bad {
			end := stage(ctx, "cncdn")
			b, e := localBlock(ctx, chunkClient, h, s.permit, s.key, c)
			end(e == nil)
			if e == nil {
				reportBlock(ctx, true, false, true, c.u(5))
				return b, nil
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			miss = true
			s.failed.Store(h, true)
		}
	}
	b, e := s.read(ctx, "chunk/"+hex.EncodeToString(c.get(1)), i)
	if e == nil {
		b, e = unpack(s.key, b, c)
	}
	reportBlock(ctx, false, miss, e == nil, c.u(5))
	return b, e
}

// Workers keep their server offset but not a private queue. A slow cache
// can hold up one in-flight block, not every fourth block in the package.
func transferChunks(ctx context.Context, count int, run func(context.Context, int, int) error) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var wg sync.WaitGroup
	var next atomic.Int64
	errs := make(chan error, 4)
	for i := range 4 {
		wg.Go(func() {
			for ctx.Err() == nil {
				j := int(next.Add(1) - 1)
				if j >= count {
					return
				}
				if e := run(ctx, i, j); e != nil {
					errs <- e
					stop()
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	if err := <-errs; err != nil {
		return err
	}
	return ctx.Err()
}

// Fetch writes one fixed package to a fresh private path. The digest must
// come from the caller's independent release information, never the CDN.
func Fetch(ctx context.Context, id uint64, dst, digest string) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	want, e := hex.DecodeString(digest)
	if e != nil || len(want) != 32 {
		return errInvalid
	}
	s, e := resolve(ctx, id)
	if e != nil {
		return e
	}
	manifest := stage(ctx, "manifest")
	b, e := s.read(ctx, fmt.Sprintf("manifest/%d/5/%d", s.gid, s.code), 0)
	if e != nil {
		manifest(false)
		return fmt.Errorf("manifest: %w", e)
	}
	list, e := chunks(b)
	manifest(e == nil)
	if e != nil {
		return fmt.Errorf("manifest format: %w", e)
	}
	f, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer func() {
		err = errors.Join(err, f.Close())
		if err != nil {
			os.Remove(dst)
		}
	}()
	transfer := stage(ctx, "chunks")
	e = s.transfer(ctx, f, list)
	transfer(e == nil)
	if e != nil {
		return fmt.Errorf("chunks: %w", e)
	}
	verify := stage(ctx, "verify")
	defer func() { verify(err == nil) }()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return e
	}
	if !bytes.Equal(want, h.Sum(nil)) {
		return errors.New("Steam package digest mismatch")
	}
	return ctx.Err()
}

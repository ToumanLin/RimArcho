package savefile

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// BenchmarkScanCompressed27MB is BenchmarkScan27MB's save read through Open and ScanSave,
// plain and as Save File Compression stores it (12 §1.3; measured in 18 §2): the plain
// case is what every save costs, the others what decompressing adds.
func BenchmarkScanCompressed27MB(b *testing.B) {
	var x bytes.Buffer
	writeSyntheticSave(&x)
	dir := b.TempDir()
	for _, c := range []struct {
		name string
		enc  func(io.Writer) io.WriteCloser
	}{
		{"plain", nil},
		{"zstd", func(w io.Writer) io.WriteCloser {
			e, _ := zstd.NewWriter(w, zstd.WithEncoderLevel(zstd.SpeedBetterCompression), zstd.WithEncoderConcurrency(1))
			return e
		}},
		{"gzip", func(w io.Writer) io.WriteCloser { return gzip.NewWriter(w) }},
	} {
		path := filepath.Join(dir, c.name+".rws")
		var file bytes.Buffer
		if c.enc == nil {
			file.Write(x.Bytes())
		} else {
			w := c.enc(&file)
			w.Write(x.Bytes())
			w.Close()
		}
		if err := os.WriteFile(path, file.Bytes(), 0o644); err != nil {
			b.Fatal(err)
		}
		scan := func() *Facts {
			o, err := Open(path, 256<<10)
			if err != nil {
				b.Fatal(err)
			}
			defer o.Close()
			f, err := ScanSave(o.Reader)
			if err != nil || f.Malformed != nil {
				b.Fatal(err, f.Malformed)
			}
			return f
		}
		b.Run(c.name, func(b *testing.B) {
			peak := peakHeap(func() { scan() })
			b.SetBytes(int64(x.Len()))
			b.ReportAllocs()
			for b.Loop() {
				scan()
			}
			b.ReportMetric(float64(peak)/(1<<20), "peak-heap-MB")
			b.ReportMetric(float64(file.Len())/(1<<20), "file-MB")
		})
		b.Run(c.name+"/head", func(b *testing.B) {
			for b.Loop() {
				if _, _, _, err := ReadHead(path); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

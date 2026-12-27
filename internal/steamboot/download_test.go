package steamboot

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zipped(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, e := z.Create("data")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.Write(b); e != nil {
		t.Fatal(e)
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}

// TestRule17BootManifest: package delivery uses a single bounded payload,
// never paths or executable instructions from a Workshop manifest (17 §5).
func TestRule17BootManifest(t *testing.T) {
	chunk := msg(nil).str(1, strings.Repeat("X", 20)).num(4, 1<<20)
	entry := msg(nil).str(1, "../../untrusted").num(2, 1<<20).str(6, string(chunk))
	wrap := func(m msg) []byte {
		b := le.AppendUint32(nil, 0x71f617d0)
		b = le.AppendUint32(b, uint32(len(m)))
		return zipped(t, append(b, m...))
	}
	m := msg(nil).str(1, string(entry))
	if got, e := chunks(wrap(m)); e != nil || len(got) != 1 {
		t.Fatal(got, e)
	}
	for _, bad := range [][]byte{nil, wrap(nil), wrap(m.str(1, string(entry))), wrap(msg(nil).str(1, string(entry[:len(entry)-1])))} {
		if _, e := chunks(bad); e == nil {
			t.Fatal("accepted invalid manifest")
		}
	}
}

// TestRule17BootIdentity: no network request or output file for an unknown
// item, a missing pin, or a cancelled operation (17 §5).
func TestRule17BootIdentity(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "target")
	if e := Fetch(context.Background(), 42, dst, strings.Repeat("0", 64)); !errors.Is(e, errInvalid) {
		t.Fatal(e)
	}
	if e := Fetch(context.Background(), Client, dst, ""); !errors.Is(e, errInvalid) {
		t.Fatal(e)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if e := Fetch(ctx, RSC, dst, strings.Repeat("0", 64)); e == nil {
		t.Fatal("cancelled")
	}
	if _, e := os.Stat(dst); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
func TestSteamFrames(t *testing.T) {
	s := cm{job: 4}
	for _, b := range [][]byte{nil, make([]byte, 7), {1, 0, 0, 128, 255, 255, 255, 255}} {
		if _, _, e := s.parse(b, 151, false); e == nil {
			t.Fatal("short frame")
		}
	}
	h := msg(nil).fixed(11, 4).num(13, 1)
	frame := le.AppendUint32(nil, 147|1<<31)
	frame = le.AppendUint32(frame, uint32(len(h)))
	frame = append(frame, h...)
	if _, ok, e := s.parse(frame, 151, false); !ok || e != nil {
		t.Fatal(e)
	}
	s.job++
	if _, ok, _ := s.parse(frame, 151, false); ok {
		t.Fatal("wrong job")
	}
}

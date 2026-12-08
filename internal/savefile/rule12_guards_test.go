package savefile_test

import (
	"bufio"
	"bytes"
	"io"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/savefile"
	"github.com/klauspost/compress/zstd"
)

// rule12Zstd compresses s as a stream (no content size in the frame) with the given window.
func rule12Zstd(t *testing.T, s string, window int) []byte {
	t.Helper()
	var b bytes.Buffer
	w, err := zstd.NewWriter(&b, zstd.WithWindowSize(window), zstd.WithSingleSegment(false))
	if err != nil {
		t.Fatal(err)
	}
	// Flushing a first part writes the frame header before the size is known.
	if _, err := io.WriteString(w, s[:10]); err != nil {
		t.Fatal(err)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, s[10:]); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// 12 §1.3: a zstd save is decoded with a 64 MB window limit: a frame asking for more does
// not decode (no unbounded memory); one within the limit does.
func TestRule12ZstdWindowLimit(t *testing.T) {
	const xml = `<?xml version="1.0" encoding="utf-8"?><savegame><meta><gameVersion>1.6.4633 rev1261</gameVersion></meta><game/></savegame>`
	read := func(b []byte) error {
		r, err := savefile.NewReader(bufio.NewReader(bytes.NewReader(b)))
		if err != nil {
			return err
		}
		defer r.Close()
		got, err := io.ReadAll(r)
		if err == nil && string(got) != xml {
			t.Fatalf("decoded %q", got)
		}
		return err
	}
	if err := read(rule12Zstd(t, xml, 32<<20)); err != nil {
		t.Fatalf("32 MB window: %v", err)
	}
	if err := read(rule12Zstd(t, xml, 128<<20)); err == nil {
		t.Fatal("a 128 MB window decoded")
	}
}

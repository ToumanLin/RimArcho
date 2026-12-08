package gui

import (
	"bytes"
	"image/png"
	"testing"
)

// 16 §8.6: an exe without icon group 3 (a development build, this test binary) gets the
// window icon drawn once, at the system's large-icon size (SM_CXICON).
func TestRule168WindowIconWithoutResource(t *testing.T) {
	b := windowIcon()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("no PNG fallback: %v", err)
	}
	want, _, _ := getMetrics.Call(smCxIcon)
	if want < 16 || want > 256 {
		want = 32
	}
	if img.Bounds().Dx() != int(want) {
		t.Fatalf("icon %d px, want SM_CXICON %d", img.Bounds().Dx(), want)
	}
}

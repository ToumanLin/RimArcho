//go:build cgo

package gui

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

// 16 §8.6: turning Archo off or on changes the running Linux window's icon at once. On a real
// GTK window, setGTKIcon replaces the icon with Pearl's and then Archo's, pixel for pixel, and
// bytes that are no picture leave the icon as it was. It needs a display, as
// TestSideButtonsHookGTK does.
func TestRule168LinuxWindowIconFollows(t *testing.T) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("no display: the linux-gui job runs these tests under xvfb-run")
		}
		t.Skip("no display")
	}
	onGTKThread(t, func(fatal func(...any), fatalf func(string, ...any)) {
		holdChildWatch() // before GTK starts, as platformApp
		onSignalStack()
		var (
			initCheck func(argc, argv uintptr) int32
			windowNew func(kind int32) uintptr
			destroy   func(widget uintptr)
			getIcon   func(window uintptr) uintptr
			width     func(pixbuf uintptr) int32
			height    func(pixbuf uintptr) int32
			stride    func(pixbuf uintptr) int32
			channels  func(pixbuf uintptr) int32
			pixels    func(pixbuf uintptr) unsafe.Pointer
		)
		for fn, name := range map[any]string{
			&initCheck: "gtk_init_check", &windowNew: "gtk_window_new", &destroy: "gtk_widget_destroy",
			&getIcon: "gtk_window_get_icon", &width: "gdk_pixbuf_get_width", &height: "gdk_pixbuf_get_height",
			&stride: "gdk_pixbuf_get_rowstride", &channels: "gdk_pixbuf_get_n_channels", &pixels: "gdk_pixbuf_get_pixels",
		} {
			sym, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
			if err != nil {
				fatal(err)
			}
			purego.RegisterFunc(fn, sym)
		}
		if initCheck(0, 0) == 0 {
			fatal("gtk_init_check failed")
		}
		window := windowNew(0) // GTK_WINDOW_TOPLEVEL
		defer destroy(window)

		check := func(archo bool) {
			want, err := png.Decode(bytes.NewReader(windowIcon(archo)))
			if err != nil {
				fatal(err)
			}
			got := getIcon(window)
			if got == 0 {
				fatalf("Archo %v: the window has no icon", archo)
			}
			w, h := want.Bounds().Dx(), want.Bounds().Dy()
			if int(width(got)) != w || int(height(got)) != h || channels(got) != 4 {
				fatalf("Archo %v: icon %dx%d with %d channels, want %dx%d with 4", archo, width(got), height(got), channels(got), w, h)
			}
			data, row := unsafe.Slice((*byte)(pixels(got)), int(stride(got))*(h-1)+w*4), int(stride(got))
			for y := range h {
				for x := range w {
					p := data[y*row+x*4:]
					if c := color.NRGBAModel.Convert(want.At(x, y)).(color.NRGBA); c != (color.NRGBA{R: p[0], G: p[1], B: p[2], A: p[3]}) {
						fatalf("Archo %v: pixel %d,%d is %v, want %v", archo, x, y, p[:4], c)
					}
				}
			}
		}
		for _, archo := range []bool{false, true, false} {
			if err := setGTKIcon(window, windowIcon(archo)); err != nil {
				fatal(err)
			}
			check(archo)
		}
		if setGTKIcon(window, []byte("not a picture")) == nil || setGTKIcon(window, nil) == nil {
			t.Error("bytes that are no picture were taken as an icon")
		}
		check(false)
	})
}

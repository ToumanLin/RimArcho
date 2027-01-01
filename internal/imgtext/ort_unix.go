//go:build (linux && amd64) || (darwin && arm64)

package imgtext

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

func loadRuntime(path string) (uintptr, error) {
	h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return 0, err
	}
	return purego.Dlsym(h, "OrtGetApiBase")
}

func modelPath(p string) (unsafe.Pointer, error) {
	b := append([]byte(p), 0)
	return unsafe.Pointer(&b[0]), nil
}

//go:uintptrescapes
func call(fn uintptr, args ...uintptr) uintptr {
	r, _, _ := purego.SyscallN(fn, args...)
	return r
}

//go:build linux && amd64

package steamworks

import (
	"errors"

	"github.com/ebitengine/purego"
)

// library is libsteam_api.so, opened with purego's dlopen: no cgo. Without cgo purego
// starts its own C runtime (fakecgo), so archo off Windows links libc dynamically.
// Darwin can use this file as it is (libsteam_api.dylib, the same 4-byte callback packing,
// pack_unix.go) once a real Mac has checked it; until then darwin keeps worker_other.go.
type library struct{ h uintptr }

// proc is one exported flat API function.
type proc uintptr

func openLibrary(path string) (*library, error) {
	h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, err
	}
	return &library{h}, nil
}

func (l *library) find(name string) (proc, error) {
	p, err := purego.Dlsym(l.h, name)
	if err != nil {
		return 0, err
	}
	if p == 0 {
		return 0, errors.New(name + " not found")
	}
	return proc(p), nil
}

// Call calls the function with the System V calling convention. Go pointers passed as
// uintptr(unsafe.Pointer(…)) in the call stay valid for it, as with purego.SyscallN.
//
//go:uintptrescapes
func (p proc) Call(a ...uintptr) (uintptr, uintptr, error) {
	r1, r2, _ := purego.SyscallN(uintptr(p), a...)
	return r1, r2, nil
}

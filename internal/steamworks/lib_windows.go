//go:build windows && amd64

package steamworks

import "syscall"

// library is steam_api64.dll, loaded with syscall: no cgo.
type library struct{ dll *syscall.DLL }

// proc is one exported flat API function.
type proc uintptr

func openLibrary(path string) (*library, error) {
	dll, err := syscall.LoadDLL(path)
	if err != nil {
		return nil, err
	}
	return &library{dll}, nil
}

func (l *library) find(name string) (proc, error) {
	p, err := l.dll.FindProc(name)
	if err != nil {
		return 0, err
	}
	return proc(p.Addr()), nil
}

// Call calls the function with the platform's C calling convention. Go pointers passed as
// uintptr(unsafe.Pointer(…)) in the call stay valid for it, as with syscall.Proc.Call.
//
//go:uintptrescapes
func (p proc) Call(a ...uintptr) (uintptr, uintptr, error) {
	r1, r2, e := syscall.SyscallN(uintptr(p), a...)
	return r1, r2, e
}

package imgtext

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// RuntimeFile is ONNX Runtime's library in the component's folder.
const RuntimeFile = "onnxruntime.dll"

// loadRuntime returns the address of OrtGetApiBase. Windows ships an older onnxruntime.dll
// in System32: the full path, with the library's own folder first for what it needs,
// never finds that one.
func loadRuntime(path string) (uintptr, error) {
	h, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return 0, err
	}
	return windows.GetProcAddress(h, "OrtGetApiBase")
}

// modelPath is a wide string on Windows (ORTCHAR_T).
func modelPath(p string) (unsafe.Pointer, error) {
	u, err := syscall.UTF16PtrFromString(p)
	return unsafe.Pointer(u), err
}

//go:uintptrescapes
func call(fn uintptr, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(fn, args...)
	return r
}

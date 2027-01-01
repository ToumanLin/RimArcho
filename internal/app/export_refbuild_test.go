package app

import "os"

// HookRefRead has f hear every Mod file a reference index build opens, until the returned
// function is called.
func HookRefRead(f func(path string)) func() {
	refReadFile = func(p string) ([]byte, error) { f(p); return os.ReadFile(p) }
	return func() { refReadFile = os.ReadFile }
}

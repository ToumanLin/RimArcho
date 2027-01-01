// Package fileop is the os calls a launch changes files with. Each says what it did to
// whoever watches the folder, so a test can stop a launch after every one of them
// (TestRule09LaunchStops); without a watcher they are the os calls and nothing else. The
// test fails on a file a launch changed without saying so, which is how a new os call in
// that code is noticed.
package fileop

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

// Watcher is told of each change once it is on the disk: what was done and the paths it
// changed.
type Watcher func(op string, paths ...string)

var (
	watching sync.Mutex
	watchers atomic.Pointer[map[string]Watcher] // by folder; nil but in tests
)

// Watch has w told of every change below root until the returned function is called. Only
// tests watch.
func Watch(root string, w Watcher) func() {
	set := func(change func(map[string]Watcher)) {
		watching.Lock()
		defer watching.Unlock()
		next := map[string]Watcher{}
		if now := watchers.Load(); now != nil {
			maps.Copy(next, *now)
		}
		change(next)
		if len(next) == 0 {
			watchers.Store(nil)
			return
		}
		watchers.Store(&next)
	}
	key := strings.ToLower(filepath.Clean(root)) + string(filepath.Separator)
	set(func(m map[string]Watcher) { m[key] = w })
	return func() { set(func(m map[string]Watcher) { delete(m, key) }) }
}

func watcher(path string) Watcher {
	now := watchers.Load()
	if now == nil {
		return nil
	}
	path = strings.ToLower(filepath.Clean(path))
	for root, w := range *now {
		if strings.HasPrefix(path, root) {
			return w
		}
	}
	return nil
}

// Done reports a change made without the functions below (a link, a stream).
func Done(op string, paths ...string) {
	if w := watcher(paths[0]); w != nil {
		w(op, paths...)
	}
}

func done(err error, op string, paths ...string) error {
	if err == nil {
		Done(op, paths...)
	}
	return err
}

// Rename is os.Rename.
func Rename(from, to string) error { return done(os.Rename(from, to), "rename", from, to) }

// Remove is os.Remove.
func Remove(path string) error { return done(os.Remove(path), "remove", path) }

// RemoveAll is os.RemoveAll.
func RemoveAll(path string) error { return done(os.RemoveAll(path), "remove all", path) }

// Mkdir is os.Mkdir.
func Mkdir(path string, perm os.FileMode) error { return done(os.Mkdir(path, perm), "mkdir", path) }

// MkdirAll is os.MkdirAll.
func MkdirAll(path string, perm os.FileMode) error {
	return done(os.MkdirAll(path, perm), "mkdir all", path)
}

// WriteFile is os.WriteFile. A watcher also sees the file cut off in the middle, as a
// process that ends while it writes leaves it.
func WriteFile(path string, data []byte, perm os.FileMode) error {
	if w := watcher(path); w != nil && len(data) > 1 {
		if err := os.WriteFile(path, data[:len(data)/2], perm); err != nil {
			return err
		}
		w("write half of", path)
	}
	return done(os.WriteFile(path, data, perm), "write", path)
}

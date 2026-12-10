package gametest

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// steamLibraryLoaded names a Steam library mapped into the process, or "": an offline run stops
// at once when one appears (20 §2). Native 1.7 on Linux loads libsteam_api.so for
// SteamAPI_Init, which loads Steam's steamclient.so.
func steamLibraryLoaded(pid int) string {
	return steamLibraryIn(filepath.Join("/proc", strconv.Itoa(pid), "maps"))
}

// steamLibraryIn reads a /proc/<pid>/maps file.
func steamLibraryIn(maps string) string {
	f, err := os.Open(maps)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// "address perms offset dev inode path": a mapped file's path is the last field.
		l := sc.Text()
		name := l[strings.LastIndexAny(l, " /")+1:]
		switch name {
		case "libsteam_api.so", "steamclient.so":
			return name
		}
	}
	return ""
}

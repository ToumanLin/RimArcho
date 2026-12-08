package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// steamCMDEnv is the environment for a SteamCMD process; nil inherits archo's.
// On Linux SteamCMD otherwise shares the desktop Steam client's ~/.steam and
// ~/.local/share/Steam, and can rewrite its registry and library list. On macOS it
// otherwise writes the client's ~/Library/Application Support/Steam (config/config.vdf,
// libraryfolders.vdf; seen 2026-12-08), and with HOME moved keeps all of it under that
// home. Both get a home of their own (17 §2.1); CFFIXED_USER_HOME moves the home that
// macOS's own frameworks look up. Windows SteamCMD keeps its state in its own folder.
func steamCMDEnv(exe string) ([]string, error) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return nil, nil
	}
	home, err := steamCMDHome(exe)
	if err != nil {
		return nil, err
	}
	config, data := filepath.Join(home, ".config"), filepath.Join(home, ".local", "share")
	for _, d := range []string{config, data} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, fmt.Errorf("SteamCMD needs a home folder of its own: %w", err)
		}
	}
	// exec uses the last value of a duplicated key, so these override archo's.
	env := append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+config, "XDG_DATA_HOME="+data)
	if runtime.GOOS == "darwin" {
		env = append(env, "CFFIXED_USER_HOME="+home)
	}
	return env, nil
}

// steamCMDConsoleLog is the file RimArcho reads SteamCMD's console output from (11 §3):
// logs/console_log.txt beside the program, which SteamCMD writes itself on Windows. On Linux
// SteamCMD writes no console log, so a hidden run's output is sent there (startWorkshopCMD),
// or, beside a read-only program (a distribution's steamcmd), among the logs in SteamCMD's
// own home.
func steamCMDConsoleLog(exe string) string {
	logs := filepath.Join(filepath.Dir(exe), "logs")
	if runtime.GOOS == "linux" && os.MkdirAll(logs, 0o755) != nil {
		if home, err := steamCMDHome(exe); err == nil {
			return filepath.Join(home, "Steam", "logs", "console_log.txt")
		}
	}
	return filepath.Join(logs, "console_log.txt")
}

// steamCMDOutputLog is where RimArcho keeps the output of a run it hides or holds a terminal
// for: the console log itself on Linux, where SteamCMD writes none; beside it on macOS, whose
// SteamCMD writes logs/console_log.txt itself as on Windows (seen 2026-12-08), so that the
// console log does not hold every line twice.
func steamCMDOutputLog(exe string) string {
	p := steamCMDConsoleLog(exe)
	if runtime.GOOS == "darwin" {
		return filepath.Join(filepath.Dir(p), "rimarcho_output.txt")
	}
	return p
}

// steamCMDHome is "home" next to the program when that folder is writable (RimArcho's
// own copy, or one the player unpacked), else under the user cache folder (a
// distribution's steamcmd in /usr/games). A sign-in is kept there between runs.
func steamCMDHome(exe string) (string, error) {
	abs, err := filepath.Abs(exe)
	if err != nil {
		return "", err
	}
	home := filepath.Join(filepath.Dir(abs), "home")
	if os.MkdirAll(home, 0o700) == nil {
		return home, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(cache) {
		return "", fmt.Errorf("SteamCMD needs a home folder of its own, and %s is not writable: set an absolute HOME or XDG_CACHE_HOME", filepath.Dir(abs))
	}
	home = filepath.Join(cache, "rimarcho", "steamcmd-home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		return "", fmt.Errorf("SteamCMD needs a home folder of its own: %w", err)
	}
	return home, nil
}

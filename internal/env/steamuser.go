package env

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/ToumanLin/RimArcho/internal/vdf"
)

// steamID64Base turns a Steam account ID into its 64-bit Steam ID.
const steamID64Base = 76561197960265728

// SteamSignedIn is the account name the running Steam client is signed in with. ok is false
// when Steam is not running or nobody is signed in; account is "" when Steam is signed in
// but its account name cannot be read.
func SteamSignedIn() (account string, ok bool) {
	id, autoLogin := steamActiveUser()
	if id == 0 {
		return "", false
	}
	roots := []string{registrySteamPath()}
	if runtime.GOOS != "windows" {
		home, _ := os.UserHomeDir()
		roots = defaultSteamRoots(DetectOptions{GOOS: runtime.GOOS, Home: home})
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(root, "config", "loginusers.vdf")); err == nil {
			if name := LoginUserName(b, id); name != "" {
				return name, true
			}
		}
	}
	return autoLogin, true
}

// SteamClientRoots are the candidate Steam client installs of this machine: the registry's
// SteamPath first on Windows.
func SteamClientRoots() []string {
	home, _ := os.UserHomeDir()
	return defaultSteamRoots(DetectOptions{GOOS: runtime.GOOS, Home: home})
}

// LoginUserName is the AccountName loginusers.vdf gives the account ID, or "".
func LoginUserName(b []byte, id uint32) string {
	root, err := vdf.Parse(b)
	if err != nil {
		return ""
	}
	return root.Str("users", strconv.FormatUint(steamID64Base+uint64(id), 10), "AccountName")
}

// SteamSignedInID is the 64-bit Steam ID of the account the running Steam client is signed in with, or 0.
func SteamSignedInID() uint64 {
	id, _ := steamActiveUser()
	if id == 0 {
		return 0
	}
	return steamID64Base + uint64(id)
}

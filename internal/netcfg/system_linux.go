package netcfg

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// readSystemProxy is the desktop's manual proxy (17 §2.2): KDE's kioslaverc on KDE Plasma,
// GNOME's settings (gsettings) elsewhere; with no desktop named (a terminal session) GNOME's,
// then KDE's. The environment's proxy variables come first, in ProxyFor.
func readSystemProxy() systemProxySettings {
	kde := func() systemProxySettings {
		f, err := os.Open(kioslavercPath())
		if err != nil {
			return systemProxySettings{}
		}
		defer f.Close()
		return kdeProxy(f)
	}
	desktop := strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP"))
	if strings.Contains(desktop, "KDE") {
		return kde()
	}
	if s := gnomeProxy(gsettingsProxy()); s.Enabled || desktop != "" {
		return s
	}
	return kde()
}

func kioslavercPath() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "kioslaverc")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "kioslaverc")
}

// gsettingsProxy is GNOME's proxy schema as text; "" when gsettings is missing or fails.
func gsettingsProxy() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "gsettings", "list-recursively", "org.gnome.system.proxy").Output()
	if err != nil {
		return ""
	}
	return string(b)
}

// Command macapp writes what makes a folder RimArcho.app besides the programs (17 §5):
// Contents/Info.plist, Contents/PkgInfo and Contents/Resources/RimArcho.icns (the icon of
// 16 §8.6 on Apple's grid). scripts/release-mac.sh runs it before signing the bundle.
//
//	go run ./scripts/macapp -version 1.2.0 -app dist/RimArcho.app
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/icon"
)

// BundleID names RimArcho to macOS (its preferences domain, Gatekeeper's records).
const BundleID = "io.github.toumanlin.rimarcho"

// MinimumSystem is the oldest macOS the programs run on: Go's floor.
const MinimumSystem = "13.0"

var versionRe = regexp.MustCompile(`^(\d+\.\d+\.\d+)([-+][0-9A-Za-z.-]+)?$`)

// infoPlist is the bundle's Info.plist for a version ("dev" for a development build).
// CFBundleShortVersionString takes three numbers only, so a prerelease shows its numbers
// there and its full name in CFBundleVersion.
func infoPlist(version string) (string, error) {
	short := "0.0.0"
	if version != "dev" {
		m := versionRe.FindStringSubmatch(version)
		if m == nil {
			return "", fmt.Errorf("version %q must look like 1.2.3 or 1.2.3-rc1", version)
		}
		short = m[1]
	}
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>en</string>
	<key>CFBundleDisplayName</key>
	<string>RimArcho</string>
	<key>CFBundleExecutable</key>
	<string>RimArcho</string>
	<key>CFBundleIconFile</key>
	<string>RimArcho</string>
	<key>CFBundleIdentifier</key>
	<string>` + BundleID + `</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>RimArcho</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>` + short + `</string>
	<key>CFBundleVersion</key>
	<string>` + esc(version) + `</string>
	<key>LSApplicationCategoryType</key>
	<string>public.app-category.utilities</string>
	<key>LSMinimumSystemVersion</key>
	<string>` + MinimumSystem + `</string>
	<key>NSHighResolutionCapable</key>
	<true/>
	<key>NSHumanReadableCopyright</key>
	<string>Copyright (c) 2026 Touman Lin, MIT License</string>
	<key>NSSupportsAutomaticGraphicsSwitching</key>
	<true/>
</dict>
</plist>
`, nil
}

func write(app, version string) error {
	plist, err := infoPlist(version)
	if err != nil {
		return err
	}
	contents := filepath.Join(app, "Contents")
	if err := os.MkdirAll(filepath.Join(contents, "Resources"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(contents, "PkgInfo"), []byte("APPL????"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(contents, "Resources", "RimArcho.icns"), icon.ICNS(), 0o644)
}

func main() {
	version := flag.String("version", "dev", "version, 1.2.3 or 1.2.3-rc1")
	app := flag.String("app", "RimArcho.app", "the bundle folder")
	flag.Parse()
	if err := write(*app, *version); err != nil {
		fmt.Fprintln(os.Stderr, "macapp:", err)
		os.Exit(1)
	}
}

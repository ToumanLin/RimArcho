package main

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 17 §5: RimArcho.app's Info.plist names the window program, the icon and the bundle id,
// and carries the release version (three numbers in the short version, the full one in
// CFBundleVersion); the bundle gets its PkgInfo and icon.
func TestBundleFiles(t *testing.T) {
	app := filepath.Join(t.TempDir(), "RimArcho.app")
	if err := write(app, "1.2.0-rc1"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	// The keys and values in order, as macOS reads them.
	dec := xml.NewDecoder(strings.NewReader(string(b)))
	dec.Strict, dec.Entity = false, xml.HTMLEntity
	kv := map[string]string{}
	key := ""
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok {
			var s string
			switch se.Name.Local {
			case "key":
				dec.DecodeElement(&s, &se)
				key = s
			case "string":
				dec.DecodeElement(&s, &se)
				kv[key] = s
			case "true":
				kv[key] = "true"
			}
		}
	}
	for k, want := range map[string]string{
		"CFBundleExecutable": "RimArcho", "CFBundleIconFile": "RimArcho", "CFBundleIdentifier": BundleID,
		"CFBundlePackageType": "APPL", "CFBundleShortVersionString": "1.2.0", "CFBundleVersion": "1.2.0-rc1",
		"LSMinimumSystemVersion": "13.0", "NSHighResolutionCapable": "true",
	} {
		if kv[k] != want {
			t.Errorf("%s = %q, want %q", k, kv[k], want)
		}
	}
	if p, _ := os.ReadFile(filepath.Join(app, "Contents", "PkgInfo")); string(p) != "APPL????" {
		t.Error("PkgInfo", string(p))
	}
	if i, err := os.ReadFile(filepath.Join(app, "Contents", "Resources", "RimArcho.icns")); err != nil || string(i[:4]) != "icns" {
		t.Error("icon", err)
	}
	if _, err := infoPlist("1.2"); err == nil {
		t.Error("accepted a bad version")
	}
}

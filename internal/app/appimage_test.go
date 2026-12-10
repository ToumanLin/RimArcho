package app

import "testing"

// 17 §5: a program runs from an AppImage when $APPIMAGE names the file and the program lies
// inside $APPDIR; a program elsewhere that inherited both (a game, a tool) does not.
func TestAppImageOf(t *testing.T) {
	env := map[string]string{"APPIMAGE": "/home/p/RimArcho-1.2.0-x86_64.AppImage", "APPDIR": "/tmp/.mount_RimArcX"}
	get := func(k string) string { return env[k] }
	for _, c := range []struct {
		goos, exe, want string
	}{
		{"linux", "/tmp/.mount_RimArcX/usr/bin/rimarcho", env["APPIMAGE"]},
		{"linux", "/tmp/.mount_RimArcXY/usr/bin/rimarcho", ""},
		{"linux", "/home/p/rimarcho/rimarcho", ""},
		{"windows", "/tmp/.mount_RimArcX/usr/bin/rimarcho", ""},
	} {
		if got := appImageOf(c.goos, c.exe, get); got != c.want {
			t.Errorf("%s %s: %q, want %q", c.goos, c.exe, got, c.want)
		}
	}
	if got := appImageOf("linux", "/tmp/.mount_RimArcX/usr/bin/rimarcho", func(string) string { return "" }); got != "" {
		t.Errorf("no environment: %q", got)
	}
}

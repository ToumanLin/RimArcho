package app_test

import (
	"github.com/ToumanLin/RimArcho/internal/app"
	"testing"
)

// A failed launch-history read blocks writes but leaves previews available (10 §2).
func TestTextureGameCheckFailure(t *testing.T) {
	t.Parallel()
	e, enc, _ := texSetup(t)
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
	if _, err := e.App.Store.DB.Exec("ALTER TABLE launch RENAME TO launch_away"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.RunningGame(); err == nil {
		t.Fatal("missing fault")
	}
	for _, dry := range []bool{true, false} {
		_, convert := e.App.OptimizeTextures(app.TextureRun{Scope: app.TexAll, DryRun: dry})
		_, clean := e.App.CleanTextures(nil, app.TexAll, dry)
		_, cache := e.App.CleanTextureCaches(dry)
		_, tests := e.App.CleanTestTextureCaches(dry)
		for name, err := range map[string]error{"convert": convert, "clean": clean, "cache": cache, "tests": tests} {
			if (err == nil) != dry {
				t.Errorf("%s dry=%t: %v", name, dry, err)
			}
		}
	}
	if enc.files != 0 {
		t.Error("encoder ran")
	}
}

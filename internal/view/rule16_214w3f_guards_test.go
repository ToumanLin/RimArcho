package view_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.14 "Accounts": a signed-in managed SteamCMD's row offers "log in again" and "log out"
// (signed out it offers "log in" only).
func TestRule16214W3fSignedInAccountRow(t *testing.T) {
	view.SetLang("en")
	e, _, _ := shellEnv(t)
	e.App.SteamCMDNoPath = true
	exe := filepath.Join(e.App.LocalDir(), "steamcmd", deps.SteamCMDExecutable())
	e.WriteFile(exe, "offline fixture")
	if err := e.App.Store.SetMeta("cfg:steamcmd.account", "dummyPlayer"); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte(strings.ToLower(exe) + "\x00" + "dummyPlayer"))
	if err := e.App.Store.SetMeta("account:steamcmd:"+hex.EncodeToString(h[:])+":", `{"loggedIn":true,"state":"signed in"}`); err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, a := range view.AccountGroup(e.App).Items[0].Actions {
		labels = append(labels, a.Label)
	}
	if strings.Join(labels, "|") != "log in again|log out" {
		t.Fatalf("signed-in SteamCMD actions %q, want log in again, log out", labels)
	}
}

// 16 §2.14 "Network": before any request the proxy row says the route a request would take
// now ("now: direct"); "last: …" is only for a request that was made.
func TestRule16214W3fRouteBeforeAnyRequest(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	e.MustRun("config", "set", "network.proxy", "off")
	if _, ok := netcfg.LastUsed(false); ok {
		t.Skip("a request already ran in this process; the row says last:")
	}
	if p := view.NetworkGroup(e.App).Items[0]; p.ValueNote != "now: direct" {
		t.Fatalf("proxy row before any request: %q, want now: direct", p.ValueNote)
	}
}

// 16 §2.14 "Ignored warnings": what the player stopped is listed newest first, after the
// "restore all" row.
func TestRule16214W3fIgnoredNewestFirst(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Older"), testkit.Mod{PackageID: "tester.older", Name: "Older Mod", Supported: []string{"1.5"}})
	e.WriteMod(filepath.Join(mods, "Newer"), testkit.Mod{PackageID: "tester.newer", Name: "Newer Mod", Supported: []string{"1.5"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.older", "tester.newer")
	e.AddEnv(false)
	e.MustRun("scan")
	at := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	e.App.Now = func() time.Time { return at }
	if err := e.App.SetVersionMute([]string{"pkg:tester.older"}, "1.6", true); err != nil {
		t.Fatal(err)
	}
	at = at.Add(48 * time.Hour)
	if err := e.App.SetVersionMute([]string{"pkg:tester.newer"}, "1.6", true); err != nil {
		t.Fatal(err)
	}
	g := view.IgnoredGroup(e.App, nil)
	if len(g.Items) != 3 || g.Items[0].Key != "ignored.all" {
		t.Fatalf("ignored rows %+v", g.Items)
	}
	if g.Items[1].Label != "Newer Mod" || g.Items[2].Label != "Older Mod" {
		t.Fatalf("not newest first: %q, %q", g.Items[1].Label, g.Items[2].Label)
	}
}

// 16 §2.14 "Folders": a folder that is gone says so on its own row ("directory unavailable;
// enter its new location, or reconnect the drive"); a folder that is there shows the drive
// meter "<free> free of <total>".
func TestRule16214W3fFolderRowStatusAndMeter(t *testing.T) {
	view.SetLang("en")
	e, _, _ := shellEnv(t)
	if err := os.Rename(e.Workshop, e.Workshop+"-gone"); err != nil {
		t.Fatal(err)
	}
	var gone, meter bool
	for _, it := range view.DirectoryGroup(e.App).Items {
		if filepath.Clean(it.Value) == filepath.Clean(e.Workshop) {
			gone = it.Note == "directory unavailable; enter its new location, or reconnect the drive"
			if !gone {
				t.Errorf("missing Workshop folder row: %+v", it)
			}
			continue
		}
		if it.Disk != nil && strings.Contains(it.Disk.Text, " free of ") {
			meter = true
		}
	}
	if !gone || !meter {
		t.Fatalf("missing folder note %v, drive meter %v", gone, meter)
	}
}

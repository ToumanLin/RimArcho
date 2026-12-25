package app

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// TestRule16RSCPromisedOnlyWhereConsentIsEnough: a text may say that Improve network
// stability turns on RSC only where nothing else keeps RSC from running: not with SteamCMD
// chosen, not with a proxy of the player's own (16 §2.15).
func TestRule16RSCPromisedOnlyWhereConsentIsEnough(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("RSC is for Windows x64")
	}
	saved := workshopDigest
	defer func() { workshopDigest = saved }()
	workshopDigest = strings.Repeat("0", 64)
	home := t.TempDir()
	db, err := store.Open(filepath.Join(home, "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{Store: db, SelfVersion: "1.2.3", Home: home}
	for _, c := range []struct {
		engine, proxy, research string
		want                    bool
	}{
		{"", "", "", true}, {"", "system", "off", true}, {"connector", "", ResearchOn, true},
		{"steamcmd", "", "", false}, {"", "off", "", false}, {"", "socks5://127.0.0.1:1", ResearchOn, false},
	} {
		for k, v := range map[string]string{"workshop.engine": c.engine, "network.proxy": c.proxy, "network.research": c.research} {
			if err := a.Store.SetMeta("cfg:"+k, v); err != nil {
				t.Fatal(err)
			}
		}
		if got := a.ConnectorAwaitsConsent(); got != c.want {
			t.Errorf("%+v: promised %t", c, got)
		}
		if on := a.ConnectorIssue() == nil; on != (c.want && c.research == ResearchOn) {
			t.Errorf("%+v: RSC runs %t", c, on)
		}
	}
	if err := a.Store.SetMeta("cfg:network.research", "off"); err != nil {
		t.Fatal(err)
	}
	if err := a.ConnectorIssue(); !errors.Is(err, ErrConnectorResearch) {
		t.Errorf("without consent and with a proxy the reason is %v, want the consent first", err)
	}
}

package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 15 §7.2: archo-redact.json holds the private values RimArcho knows: the signed-in Steam
// name, the SteamID64 and the SteamCMD account.
func TestRule15RedactListHoldsSteamCMDAccount(t *testing.T) {
	e := testkit.New(t)
	a := e.App
	a.SelfProgram = t.TempDir()
	a.SteamSignedIn = func() (string, bool) { return "fakelogin", true }
	a.SteamSignedInID = func() uint64 { return 76561198000000001 }
	if err := a.Store.SetMeta("cfg:steamcmd.account", "fakecmdaccount"); err != nil {
		t.Fatal(err)
	}
	if err := a.WriteAgentConfig(a.AgentStatus()); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(a.AgentConfigDir(), "pi", "archo-redact.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Values []map[string]string `json:"values"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, v := range doc.Values {
		got[v["value"]] = v["placeholder"]
	}
	want := map[string]string{"fakelogin": "<steam-account>", "76561198000000001": "<steam-id>", "fakecmdaccount": "<steam-account>"}
	if len(got) != len(want) {
		t.Fatalf("redact values %v, want %v", got, want)
	}
	for v, p := range want {
		if got[v] != p {
			t.Errorf("redact value %q: placeholder %q, want %q (all: %v)", v, got[v], p, got)
		}
	}
}

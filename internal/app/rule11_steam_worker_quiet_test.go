package app_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// residueEnv is a home whose Workshop folder 4001 Steam's manifest lists as installed only,
// with a Steam client (faked) that still has it subscribed; asked collects the worker starts.
func residueEnv(t *testing.T) (*testkit.Env, *[][]string) {
	t.Helper()
	e := setup(t, false)
	e.AddWorkshop("4001", testkit.Sample("tester.kept", "Kept"))
	e.AddWorkshop("4003", testkit.Sample("tester.other", "Other")) // keeps the subscription list non-empty
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.kept")
	scanNow(t, e)
	e.DropFromDetails("4001")
	steamDLL(e)
	asked := &[][]string{}
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		*asked = append(*asked, args)
		var out []string
		for _, s := range args[1:] {
			id, _ := strconv.ParseUint(s, 10, 64)
			out = append(out, steamworks.StateLine(id, steamworks.ItemInstalled|steamworks.ItemSubscribed))
		}
		return strings.Join(append(out, steamworks.DoneLine(args[0], len(args)-1)), "\n"), nil
	}
	return e, asked
}

// kept reports whether Kept (4001) is residue and whether that is unconfirmed.
func kept(t *testing.T, e *testkit.Env) (residue, unconfirmed bool) {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	m := st.Ix.ByID[refID(t, e, "Kept", "")]
	return m.Residue, m.ResidueUnconfirmed
}

// 04 §1.2 (GitHub #67): the Steam client's residue answers are kept in the database, so a
// read session or another process (the window's automatic rescans are child processes)
// reuses them for residueAskTTL instead of starting the Steam worker again.
func TestRule04ResidueAnswersSharedAcrossSessions(t *testing.T) {
	t.Parallel()
	e, asked := residueEnv(t)
	scanNow(t, e)
	if len(*asked) != 1 {
		t.Fatalf("asked %v", *asked)
	}
	r, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := r.Scan(false); err != nil {
		t.Fatal(err)
	}
	if len(*asked) != 1 {
		t.Fatalf("a read session asked again: %v", *asked)
	}
	if res, _ := kept(t, e); res {
		t.Fatal("the shared answer was not used")
	}
}

// 11 §2 (GitHub #67): while the worker runs, Steam sees RimWorld running and suspends the
// game's Workshop work, and a full validation starts over. No scan starts the worker while
// Steam has Workshop work of the game: appmanifest_294100.acf flags more than "fully
// installed", the Workshop manifest says NeedsUpdate or NeedsDownload, or a subscribed item
// is not on disk yet. Meanwhile the last answer stands; without one, the residue is
// unconfirmed.
func TestRule11NoSteamWorkerWhileSteamUpdates(t *testing.T) {
	t.Parallel()
	e, asked := residueEnv(t)
	manifest := filepath.Join(e.Steam, "steamapps", "appmanifest_294100.acf")
	flags := func(n int) {
		e.WriteFile(manifest, "\"AppState\"\n{\n\t\"appid\"\t\t\"294100\"\n\t\"StateFlags\"\t\t\""+strconv.Itoa(n)+"\"\n}\n")
	}
	expect := func(what string, n int) {
		t.Helper()
		scanNow(t, e)
		if len(*asked) != n {
			t.Fatalf("%s: %d worker starts, want %d", what, len(*asked), n)
		}
	}

	flags(4 | 2 | 1024) // an update required and started
	expect("game update running", 0)
	if res, un := kept(t, e); !res || !un {
		t.Fatalf("no answer yet: residue %v, unconfirmed %v", res, un)
	}
	flags(4)
	expect("Steam idle", 1)
	e.Advance(11 * time.Minute) // the answer is stale

	flags(4 | 1024)
	expect("game update running again", 1)
	if res, un := kept(t, e); res || un {
		t.Fatalf("the last answer should stand: residue %v, unconfirmed %v", res, un)
	}
	flags(4)

	acf := filepath.Join(e.Steam, "steamapps", "workshop", "appworkshop_294100.acf")
	for _, flag := range []string{"NeedsUpdate", "NeedsDownload"} {
		e.WriteFile(acf, strings.Replace(readFile(t, acf), "\"appid\"\t\t\"294100\"", "\"appid\"\t\t\"294100\"\n\t\""+flag+"\"\t\t\"1\"", 1))
		expect(flag, 1)
		e.DropFromDetails("4001") // rewrites the manifest without the flag
	}

	e.Subscribe("4999") // subscribed, not downloaded yet
	expect("a download pending", 1)
	e.Unsubscribe("4999")
	expect("Steam idle again", 2)
}

// 11 §2 (GitHub #67): a worker no player action asked for (the residue ask of an automatic
// rescan, `scan --background`) starts at most once per autoWorkerGap, 30 minutes, across
// every process: the stamp is in the database, and a failed start counts. A scan the player
// asked for still asks once an answer is older than residueAskTTL.
func TestRule11AutomaticSteamWorkerAtMostEvery30Minutes(t *testing.T) {
	t.Parallel()
	e, asked := residueEnv(t)
	bg := func(what string, n int) {
		t.Helper()
		r, err := e.App.ReadSession()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		r.Background = 1
		if _, err := r.Scan(false); err != nil {
			t.Fatal(err)
		}
		if len(*asked) != n {
			t.Fatalf("%s: %d worker starts, want %d", what, len(*asked), n)
		}
	}
	bg("first automatic rescan", 1)
	e.Advance(11 * time.Minute)
	bg("11 minutes later", 1)
	if res, un := kept(t, e); res || un {
		t.Fatalf("while held back the last answer stands: residue %v, unconfirmed %v", res, un)
	}
	scanNow(t, e) // the player's rescan
	if len(*asked) != 2 {
		t.Fatalf("the player's rescan did not ask: %v", *asked)
	}
	e.Advance(11 * time.Minute)
	bg("22 minutes after the first", 2)
	e.Advance(9 * time.Minute)
	worker := e.App.SteamWorker
	e.App.SteamWorker = func(dir string, args []string) (string, error) {
		*asked = append(*asked, args)
		return "", nil // did not finish
	}
	bg("31 minutes after the first", 3)
	e.App.SteamWorker = worker
	e.Advance(11 * time.Minute)
	bg("a failed start counts", 3)
}

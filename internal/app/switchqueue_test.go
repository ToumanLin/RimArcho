package app_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// switchSteam is a stand-in for the Steam client as the VM rounds of 2026-12-20 found it: it
// reads its Workshop list at its start, takes over the files the list names when a
// subscription follows, and deletes them (with the record) when none does.
type switchSteam struct {
	t       *testing.T
	e       *testkit.Env
	r       *app.SwitchRunner
	on      atomic.Bool
	ready   bool              // the API answers
	owned   map[string]uint32 // Steam's state of each item in this run
	reply   map[string]string // an answer other than "ok" to a subscription request
	deaf    bool              // no receipt for a request
	lost    bool              // the request is not carried out either
	src     map[string]string // the SteamCMD copies
	asked   map[string]int    // subscription requests, for the whole test
	revs    map[string]scan.ACFItem
	damaged int64
	netErr  error
	stopAt  string
	steps   []string
}

type stopHere string

func newSwitch(t *testing.T, ids ...string) (*switchSteam, []store.CreditItem) {
	t.Helper()
	e, _, items := creditEnv(t, ids...)
	steamDLL(e)
	e.AddWorkshop("7000", testkit.Sample("tester.own", "Own"))
	scanNow(t, e)
	s := &switchSteam{t: t, e: e, ready: true, owned: map[string]uint32{}, src: map[string]string{}, asked: map[string]int{}, reply: map[string]string{}, revs: map[string]scan.ACFItem{}}
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		id := it.WorkshopID
		for _, m := range ix.Mods {
			if m.ID == it.InstanceID {
				s.src[id] = ix.ModDir(m)
			}
		}
		size, _ := treeSize(t, s.src[id])
		s.revs[id] = scan.ACFItem{Manifest: "77" + id, TimeUpdated: 1790000000, Size: size}
	}
	s.on.Store(true)
	e.App.SteamRunning = s.on.Load
	e.App.SteamWorker = s.worker
	e.App.TrashFunc = func(p string) error { return creditRecycle(e, p) }
	e.App.FreeSpace = func(string) int64 { return 1 << 40 }
	e.App.SwitchSetup = func(r *app.SwitchRunner) {
		r.Offline = func() bool { return !s.on.Load() }
		r.Remote = func(_ context.Context, ids []string) (map[string]scan.ACFItem, error) {
			out := map[string]scan.ACFItem{}
			for _, id := range ids {
				if rev, ok := s.revs[id]; ok {
					out[id] = rev
				}
			}
			return out, s.netErr
		}
		r.Verify = func(_ context.Context, dir, id string, manifest uint64) (app.SwitchVerified, error) {
			n, files := treeSize(t, dir)
			return app.SwitchVerified{Manifest: manifest, Damaged: s.damaged, Files: files, Bytes: n}, s.netErr
		}
		r.Step = func(name string) {
			s.steps = append(s.steps, name)
			if s.stopAt != "" && strings.HasPrefix(name, s.stopAt) {
				panic(stopHere(name))
			}
		}
	}
	s.r = app.NewSwitchRunner(e.App)
	return s, items
}

func treeSize(t *testing.T, dir string) (size int64, files int) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == ".rimarcho" {
			return filepath.SkipDir // RimArcho's own record, never copied
		}
		if err != nil || d.IsDir() {
			return err
		}
		st, err := d.Info()
		if err == nil {
			size, files = size+st.Size(), files+1
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return size, files
}

func (s *switchSteam) worker(_ string, args []string) (string, error) {
	if !s.on.Load() || !s.ready {
		return "ERROR not signed in", nil
	}
	if args[0] == steamworks.Subscribe && s.deaf {
		for _, id := range args[1:] {
			s.asked[id]++
			if !s.lost {
				s.owned[id] |= steamworks.ItemSubscribed
			}
		}
		return "", errors.New("lost receipt")
	}
	var out []string
	for _, id := range args[1:] {
		n, _ := strconv.ParseUint(id, 10, 64)
		switch args[0] {
		case steamworks.State:
			out = append(out, steamworks.StateLine(n, s.owned[id]))
		case steamworks.Subscribe:
			s.asked[id]++
			if r := s.reply[id]; r != "" {
				out = append(out, steamworks.ItemLine(n, r, s.owned[id]))
				continue
			}
			s.owned[id] |= steamworks.ItemSubscribed
			s.e.Subscribe(id)
			out = append(out, steamworks.ItemLine(n, "ok", s.owned[id]))
		default:
			s.t.Error("unexpected Steam call", args)
		}
	}
	return strings.Join(append(out, steamworks.DoneLine(args[0], len(args)-1)), "\n"), nil
}

// start is Steam starting: it reads its list.
func (s *switchSteam) start() {
	s.owned = map[string]uint32{}
	acf := scan.ReadACF(s.e.Workshop)
	for id, rec := range acf.Items {
		if st, err := os.Stat(filepath.Join(s.e.Workshop, id)); err == nil && st.IsDir() && rec.Installed {
			s.owned[id] = steamworks.ItemInstalled
		}
		if rec.Subscribed && acf.HasDetails {
			s.owned[id] |= steamworks.ItemSubscribed
		}
	}
	s.on.Store(true)
}

// exit is Steam exiting: unsubscribed files are gone, and the list is written.
func (s *switchSteam) exit() {
	s.clean()
	s.on.Store(false)
}

func (s *switchSteam) clean() {
	for id, st := range s.owned {
		if st&steamworks.ItemSubscribed == 0 {
			delete(s.owned, id)
			s.e.Remove(filepath.Join(s.e.Workshop, id))
		}
	}
	s.e.Subscribe("7000") // writes the list without them
}

// pass runs one pass; a stop asked for by stopAt is a killed process: a new runner follows.
func (s *switchSteam) pass() (st app.SwitchStatus, stopped bool) {
	s.t.Helper()
	defer func() {
		if p := recover(); p != nil {
			if _, ok := p.(stopHere); !ok {
				panic(p)
			}
			s.stopAt, stopped = "", true
			s.r = app.NewSwitchRunner(s.e.App)
		}
	}()
	st, err := s.r.Pass(s.t.Context(), nil)
	if err != nil {
		s.t.Fatal(err)
	}
	return st, false
}

// passes runs n passes, 4 s apart.
func (s *switchSteam) passes(n int) (st app.SwitchStatus, stopped bool) {
	s.t.Helper()
	for range n {
		var now bool
		st, now = s.pass()
		stopped = stopped || now
		s.e.Advance(4 * time.Second)
	}
	return st, stopped
}

func (s *switchSteam) queue(items []store.CreditItem) {
	s.t.Helper()
	var refs []string
	for _, it := range items {
		refs = append(refs, it.WorkshopID)
	}
	if err := s.e.App.QueueSteamSwitch(refs, nil); err != nil {
		s.t.Fatal(err)
	}
}

func (s *switchSteam) states() string {
	s.t.Helper()
	items, err := s.e.App.SwitchQueue()
	if err != nil {
		s.t.Fatal(err)
	}
	var out []string
	for _, it := range items {
		out = append(out, it.State)
	}
	return strings.Join(out, " ")
}

func (s *switchSteam) want(states string) {
	s.t.Helper()
	if got := s.states(); got != states {
		s.t.Fatalf("states %q, want %q (%s; steps %v)", got, states, s.r.Why(), s.steps)
	}
}

func (s *switchSteam) inSteam(id string) bool {
	_, err := os.Stat(filepath.Join(s.e.Workshop, id))
	return err == nil
}

func (s *switchSteam) stage(id string) string {
	return filepath.Join(s.e.App.LocalDir(), "steam-switch", id)
}

func (s *switchSteam) kept(items []store.CreditItem) {
	s.t.Helper()
	for _, it := range items {
		if _, err := os.Stat(s.src[it.WorkshopID]); err != nil {
			s.t.Fatal("the SteamCMD copy is gone", err)
		}
	}
}

// finished checks the end every path must come to: Steam owns the files, each item was
// asked for once, and the credit worker replaces the copy without another request.
func (s *switchSteam) finished(items []store.CreditItem) {
	s.t.Helper()
	pending, err := s.e.App.CreditPending()
	if err != nil {
		s.t.Fatal(err)
	}
	for _, it := range items {
		if s.asked[it.WorkshopID] != 1 || !s.inSteam(it.WorkshopID) || s.owned[it.WorkshopID] != 5 {
			s.t.Fatal(it.WorkshopID, "requests", s.asked, "state", s.owned)
		}
		i := slices.IndexFunc(pending, func(p store.CreditItem) bool { return p.WorkshopID == it.WorkshopID })
		if i < 0 || pending[i].State != "subscribed" {
			s.t.Fatal("not handed over as subscribed", pending)
		}
		if _, err := os.Stat(s.stage(it.WorkshopID)); err == nil {
			s.t.Fatal("staging copy left")
		}
	}
	s.kept(items) // recycling is the credit worker's, after its own checks
	if err := s.e.App.CreditStep(nil); err != nil {
		s.t.Fatal(err)
	}
	for _, it := range items {
		if s.asked[it.WorkshopID] != 1 {
			s.t.Fatal("asked again by the credit worker")
		}
	}
}

// TestRule11SwitchQueue: 11 §1. One confirmation is enough: the copies are verified and
// copied while Steam runs, put in place once Steam has exited by itself, and subscribed at
// its next start with one request each. RimArcho asks nothing in between.
func TestRule11SwitchQueue(t *testing.T) {
	t.Parallel()
	s, items := newSwitch(t, "8100", "8101")
	s.queue(items)
	s.want("queued queued")
	s.passes(3)
	s.want("staged staged")
	if st, _ := s.pass(); st.Phase != app.SwitchPhaseExit || s.inSteam("8100") {
		t.Fatal("waits for Steam's exit with nothing in its folder", st.Phase)
	}
	s.exit()
	if s.pass(); s.inSteam("8100") {
		t.Fatal("placed before Steam was gone for a moment: it restarts itself for updates")
	}
	s.e.Advance(4 * time.Second)
	st, _ := s.pass()
	s.want("placed placed")
	if st.Phase != app.SwitchPhaseStart {
		t.Fatal(st.Phase)
	}
	acf := scan.ReadACF(s.e.Workshop)
	if rec := acf.Items["8100"]; rec == nil || !rec.Installed || rec.Subscribed || rec.Manifest != "778100" {
		t.Fatal("record", rec)
	}
	s.start()
	s.ready = false
	s.passes(100) // no deadline: Steam may sit at its sign-in window
	s.want("placed placed")
	if len(s.asked) != 0 {
		t.Fatal(s.asked)
	}
	s.ready = true
	st, _ = s.pass()
	s.want("done done")
	if st.Next != 0 || !st.Handed {
		t.Fatal(st)
	}
	s.finished(items)
}

// TestRule11SwitchStop: 11 §1. RimArcho or Windows stopping at any step leaves a state the
// next start recovers from: every copy still ends up subscribed once, with its files in
// Steam's folder, and the SteamCMD copy is there until then.
func TestRule11SwitchStop(t *testing.T) {
	t.Parallel()
	run := func(t *testing.T, stopAt string, copying bool) []string {
		s, items := newSwitch(t, "8100", "8101")
		if copying {
			setup := s.e.App.SwitchSetup
			s.e.App.SwitchSetup = func(r *app.SwitchRunner) {
				setup(r)
				r.Rename = func(string, string) error { return errors.New("cannot move") }
			}
			s.r = app.NewSwitchRunner(s.e.App)
		}
		s.queue(items)
		s.stopAt = stopAt
		s.passes(5)
		s.exit()
		s.passes(5)
		s.kept(items)
		s.start()
		s.passes(5)
		// a request without a receipt is settled at the next start of Steam at the latest
		s.exit()
		s.passes(5)
		s.start()
		s.passes(12)
		s.want("done done")
		if s.stopAt != "" {
			t.Fatal("never came to", stopAt)
		}
		s.finished(items)
		return s.steps
	}
	for _, copying := range []bool{false, true} {
		steps := run(t, "", copying)
		slices.Sort(steps)
		for _, step := range slices.Compact(steps) {
			t.Run(fmt.Sprintf("copy=%v/%s", copying, step), func(t *testing.T) {
				t.Parallel()
				run(t, step, copying)
			})
		}
	}
}

// TestRule11SwitchWithdraw: 11 §1. When RimArcho closes, or the player cancels, while the
// copies are in place and Steam is still closed, they are taken out again and Steam's list
// is as Steam wrote it: nobody would subscribe them at Steam's start, and Steam would delete
// them. A stop in the middle of that is recovered too.
func TestRule11SwitchWithdraw(t *testing.T) {
	t.Parallel()
	for _, stopAt := range []string{"", "withdrawing", "unlisted", "back 8100", "back 8101"} {
		t.Run("stop at "+stopAt, func(t *testing.T) {
			t.Parallel()
			s, items := newSwitch(t, "8100", "8101")
			s.queue(items)
			s.passes(4)
			s.exit()
			path := scan.ACFPathFor(s.e.Workshop)
			before, _ := os.ReadFile(path)
			s.passes(3)
			s.want("placed placed")
			s.stopAt = stopAt
			func() {
				defer func() {
					if recover() != nil {
						s.r = app.NewSwitchRunner(s.e.App)
					}
				}()
				if err := s.r.Closing(t.Context()); err != nil {
					t.Fatal(err)
				}
				s.want("staged staged")
				after, _ := os.ReadFile(path)
				if string(after) != string(before) || s.inSteam("8100") || s.inSteam("8101") {
					t.Fatal("not as before")
				}
			}()
			s.stopAt = ""
			s.kept(items)
			// RimArcho opens again after Steam started without it: nothing was lost
			s.start()
			s.passes(4)
			if len(s.asked) != 0 && stopAt == "" {
				t.Fatal("subscribed copies Steam does not have", s.asked)
			}
			s.exit()
			s.passes(4)
			s.start()
			s.passes(4)
			s.want("done done")
			s.finished(items)
		})
	}
	s, items := newSwitch(t, "8100")
	s.queue(items)
	s.passes(3)
	s.exit()
	s.passes(3)
	s.want("placed")
	if err := s.e.App.CancelSteamSwitch(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.want("")
	s.kept(items)
	if _, err := os.Stat(s.stage("8100")); err == nil || s.inSteam("8100") || scan.ReadACF(s.e.Workshop).Items["8100"] != nil {
		t.Fatal("cancelled copy left behind")
	}
}

// TestRule11SwitchForeign: 11 §1. Taking copies out never deletes files somebody else put
// there, and never writes over a list that changed since.
func TestRule11SwitchForeign(t *testing.T) {
	t.Parallel()
	s, items := newSwitch(t, "8100")
	s.queue(items)
	s.passes(3)
	s.exit()
	s.passes(3)
	mine := filepath.Join(s.e.Workshop, "8100", "mine.txt")
	s.e.WriteFile(mine, "x")
	if err := s.r.Closing(t.Context()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(mine); string(b) != "x" {
		t.Fatal("another program's file is gone")
	}
	s, items = newSwitch(t, "8100")
	s.queue(items)
	s.passes(3)
	s.exit()
	s.passes(3)
	path := scan.ACFPathFor(s.e.Workshop)
	raw, _ := os.ReadFile(path)
	raw = append(raw, '\n')
	s.e.WriteFile(path, string(raw))
	if err := s.r.Closing(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.want("placed")
	if now, _ := os.ReadFile(path); string(now) != string(raw) || !s.inSteam("8100") {
		t.Fatal("changed a list it did not write")
	}
}

// TestRule11SwitchMissed: 11 §1. A start of Steam nobody used is normal: RimArcho was
// killed with copies in place and Steam deleted them, or the API did not answer in time.
// The copies go back to the queue without a reason to read, and the next exit is used.
func TestRule11SwitchMissed(t *testing.T) {
	t.Parallel()
	for _, late := range []bool{false, true} {
		s, items := newSwitch(t, "8100")
		s.queue(items)
		s.passes(3)
		s.exit()
		s.passes(3)
		s.want("placed")
		s.r = app.NewSwitchRunner(s.e.App) // killed: no Closing
		s.start()
		s.clean()
		if late {
			s.passes(5) // RimArcho opens while Steam runs, too late
			if len(s.asked) != 0 {
				t.Fatal("asked for a copy Steam deleted: a full download", s.asked)
			}
			s.want("staged")
		}
		s.exit()
		s.passes(5)
		s.want("placed")
		if q, _ := s.e.App.SwitchQueue(); q[0].Reason != "" {
			t.Fatal(q)
		}
		s.kept(items)
		s.start()
		s.passes(2)
		s.finished(items)
	}
}

// TestRule11SwitchOneRequest: 11 §1. A subscription request is sent once. Without a receipt
// Steam's state decides; an item it calls unsubscribed is not asked for again in the same
// run of Steam, since the request may still arrive.
func TestRule11SwitchOneRequest(t *testing.T) {
	t.Parallel()
	for _, lost := range []bool{false, true} {
		s, items := newSwitch(t, "8100")
		s.queue(items)
		s.passes(3)
		s.exit()
		s.passes(3)
		s.start()
		s.deaf, s.lost = true, lost
		s.passes(20)
		if s.asked["8100"] != 1 {
			t.Fatal("requests", s.asked)
		}
		if !lost {
			s.e.Subscribe("8100")
			s.want("done")
			s.finished(items)
			continue
		}
		s.want("subscribing")
		s.deaf = false
		s.exit() // Steam did not list it: it never arrived
		s.passes(5)
		s.want("placed")
		s.asked = map[string]int{}
		s.start()
		s.passes(2)
		s.finished(items)
	}
}

// TestRule11SwitchRefused: 11 §1. Steam's refusal is tried once more and then ends with
// Steam's reason; one that cannot change ends at once. The copy is kept.
func TestRule11SwitchRefused(t *testing.T) {
	t.Parallel()
	for result, tries := range map[string]int{"failed:2": 3, "failed:15": 1} {
		s, items := newSwitch(t, "8100")
		s.queue(items)
		s.passes(3)
		s.exit()
		s.passes(3)
		s.start()
		s.reply["8100"] = result
		s.passes(20)
		s.want("left")
		if q, _ := s.e.App.SwitchQueue(); q[0].Reason == "" || s.asked["8100"] != tries {
			t.Fatal(result, q, s.asked)
		}
		s.kept(items)
	}
}

// TestRule11SwitchLeaves: 11 §1. A copy whose files are not the current Workshop revision,
// before or after it was prepared, leaves the queue with a plain reason and is kept; the
// others go on. A lost connection only waits.
func TestRule11SwitchLeaves(t *testing.T) {
	t.Parallel()
	reason := func(s *switchSteam, i int) string {
		q, err := s.e.App.SwitchQueue()
		if err != nil {
			t.Fatal(err)
		}
		return q[i].Reason
	}
	s, items := newSwitch(t, "8100", "8101", "8102")
	s.queue(items)
	s.netErr = errors.New("no connection")
	st, _ := s.passes(4)
	s.want("queued queued queued")
	if st.Phase != app.SwitchPhaseRetry || reason(s, 0) != "" {
		t.Fatal(st.Phase, reason(s, 0))
	}
	s.netErr = nil
	s.e.Advance(time.Hour)
	delete(s.revs, "8101")
	s.passes(5)
	s.want("staged left staged")
	if reason(s, 1) != app.SwitchUnlisted {
		t.Fatal(reason(s, 1))
	}
	rev := s.revs["8102"]
	rev.Manifest = "99"
	s.revs["8102"] = rev // the author updates it while it waits
	s.exit()
	s.passes(3)
	s.want("placed left left")
	if reason(s, 2) != app.SwitchNotCurrent || s.inSteam("8102") {
		t.Fatal(reason(s, 2))
	}
	s.kept(items)

	for name, damage := range map[string]func(*switchSteam){
		"damaged": func(s *switchSteam) { s.damaged = 1 },
		"size":    func(s *switchSteam) { r := s.revs["8100"]; r.Size++; s.revs["8100"] = r },
	} {
		s, items := newSwitch(t, "8100")
		damage(s)
		s.queue(items)
		s.passes(2)
		if s.want("left"); reason(s, 0) != app.SwitchNotCurrent {
			t.Fatal(name, reason(s, 0))
		}
	}
	s, items = newSwitch(t, "8100")
	s.e.App.FreeSpace = func(string) int64 { return 1 << 20 }
	s.queue(items)
	s.passes(2)
	if s.want("left"); reason(s, 0) != app.SwitchNoSpace {
		t.Fatal(reason(s, 0))
	}
}

// TestRule11SwitchGuards: 11 §1. Nothing goes into Steam's folder while the game runs or
// Steam's list says updates or downloads are left; that exit is let go by and the next one
// used. A folder Steam already has for the Mod is not touched.
func TestRule11SwitchGuards(t *testing.T) {
	t.Parallel()
	s, items := newSwitch(t, "8100")
	s.queue(items)
	s.passes(3)
	path := scan.ACFPathFor(s.e.Workshop)
	s.exit()
	raw, _ := os.ReadFile(path)
	s.e.WriteFile(path, strings.Replace(string(raw), "\t\"appid\"", "\t\"NeedsDownload\"\t\t\"1\"\n\t\"appid\"", 1))
	st, _ := s.passes(4)
	if s.want("staged"); st.Phase != app.SwitchPhaseUpdates || s.inSteam("8100") {
		t.Fatal(st.Phase)
	}
	s.start()
	s.passes(2)
	s.exit()
	s.passes(3)
	s.want("placed")

	s, items = newSwitch(t, "8100")
	s.queue(items)
	s.passes(3)
	s.exit()
	s.e.WriteFile(filepath.Join(s.e.Workshop, "8100", "x.txt"), "x")
	s.passes(3)
	s.want("left")
	if b, _ := os.ReadFile(filepath.Join(s.e.Workshop, "8100", "x.txt")); string(b) != "x" {
		t.Fatal("touched a folder that was there")
	}
}

// TestRule11SwitchSteamStarts: 11 §1. Steam starting while the files go in undoes them:
// Steam's list is not written once Steam runs.
func TestRule11SwitchSteamStarts(t *testing.T) {
	t.Parallel()
	s, items := newSwitch(t, "8100", "8101")
	s.queue(items)
	s.passes(4)
	s.exit()
	before, _ := os.ReadFile(scan.ACFPathFor(s.e.Workshop))
	step := s.r.Step
	s.r.Step = func(name string) {
		if step(name); name == "renamed 8100" {
			s.start()
		}
	}
	s.passes(3)
	s.r.Step = step
	s.want("staged staged")
	after, _ := os.ReadFile(scan.ACFPathFor(s.e.Workshop))
	if string(before) != string(after) || s.inSteam("8100") || len(s.asked) != 0 {
		t.Fatal("not rolled back", s.asked)
	}
	s.exit()
	s.passes(3)
	s.start()
	s.passes(2)
	s.finished(items)
}

// TestRule11SwitchInstalling: 11 §1. A copy is handed over only when Steam reports it
// subscribed and installed; one the player unsubscribes meanwhile leaves, without a new
// request.
func TestRule11SwitchInstalling(t *testing.T) {
	t.Parallel()
	for _, dropped := range []bool{false, true} {
		s, items := newSwitch(t, "8100")
		s.queue(items)
		s.passes(3)
		s.owned["8100"] = steamworks.ItemSubscribed | steamworks.ItemDownloadPending // the player subscribed it
		s.e.Subscribe("8100")
		s.passes(20)
		s.want("subscribed")
		if p, _ := s.e.App.CreditPending(); len(p) != 0 || len(s.asked) != 0 {
			t.Fatal(p, s.asked)
		}
		if dropped {
			s.owned["8100"] = 0
			s.e.Unsubscribe("8100")
			s.passes(10)
			s.want("left")
			s.kept(items)
			continue
		}
		s.owned["8100"] = 5
		s.e.WriteMod(filepath.Join(s.e.Workshop, "8100"), testkit.Sample("credit.mod8100", "Credit 8100"))
		s.passes(10)
		s.want("done")
		if len(s.asked) != 0 {
			t.Fatal(s.asked)
		}
	}
}

// TestRule11SwitchNow: 11 §1. Switching now gives the waiting copies to the credit worker as
// an accepted credit prompt would be: Steam downloads them, each asked for once.
func TestRule11SwitchNow(t *testing.T) {
	t.Parallel()
	s, items := newSwitch(t, "8100", "8101")
	s.queue(items)
	s.passes(1)
	for range 2 { // a second click changes nothing
		if err := s.e.App.SwitchNow(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	s.want("done done")
	p, err := s.e.App.CreditPending()
	if err != nil || len(p) != 2 || p[0].State != "pending" {
		t.Fatal(p, err)
	}
	if _, err := os.Stat(s.stage("8100")); err == nil {
		t.Fatal("staging copy left")
	}
	s.kept(items)
	if err := s.e.App.CreditStep(nil); err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"8100": 1, "8101": 1}; !maps.Equal(s.asked, want) {
		t.Fatal(s.asked)
	}
}

// TestRule11SwitchPrompt: 11 §1. A credit prompt answered with reuse is not asked again
// while its copies wait; a cancelled queue leaves it unanswered, a finished one closes it.
func TestRule11SwitchPrompt(t *testing.T) {
	t.Parallel()
	s, items := newSwitch(t, "8100")
	creditDue(t, s.e, items)
	p, err := s.e.App.CreditPrompt()
	if err != nil || p == nil {
		t.Fatal(p, err)
	}
	prompt := func(want bool) {
		t.Helper()
		if now, err := s.e.App.CreditPrompt(); err != nil || (now != nil) != want {
			t.Fatal(now, err)
		}
	}
	if err := s.e.App.QueueSteamSwitch(nil, p.BatchIDs); err != nil {
		t.Fatal(err)
	}
	prompt(false)
	if err := s.e.App.CreditAnswer(p.BatchIDs, false); err == nil {
		t.Fatal("answered while it waits")
	}
	if err := s.e.App.CancelSteamSwitch(t.Context()); err != nil {
		t.Fatal(err)
	}
	prompt(true)
	if err := s.e.App.QueueSteamSwitch(nil, p.BatchIDs); err != nil {
		t.Fatal(err)
	}
	s.passes(3)
	s.exit()
	s.passes(3)
	s.start()
	s.passes(2)
	s.finished(items)
	if err := s.e.App.ClearSwitchQueue(); err != nil {
		t.Fatal(err)
	}
	s.want("")
	prompt(false)
}

// TestRule11SwitchSelection: 11 §1. A selection that cannot be switched is refused before
// anything is queued, an item another switch has under way included.
func TestRule11SwitchSelection(t *testing.T) {
	t.Parallel()
	s, items := newSwitch(t, "8100")
	reject := func(refs []string, batches []int64) {
		t.Helper()
		if err := s.e.App.QueueSteamSwitch(refs, batches); err == nil {
			t.Fatal(refs, batches)
		}
		s.want("")
	}
	reject(nil, nil)
	reject([]string{"8100"}, []int64{1})
	reject([]string{"8100", items[0].InstanceID}, nil)
	reject([]string{"8100", "9999"}, nil)
	reject(nil, []int64{1}) // not asked yet
	if _, err := s.e.App.Store.BeginHandoff(s.e.Now(), items[0], false); err != nil {
		t.Fatal(err)
	}
	reject([]string{"8100"}, nil)
}

// TestRule11SwitchDrive: 11 §1, 02 §1. With the Workshop on another drive the copies are
// prepared there, so that a rename puts them in place; cancelling (as uninstalling does)
// leaves nothing behind on it.
func TestRule11SwitchDrive(t *testing.T) {
	t.Parallel()
	s, items := newSwitch(t, "8100")
	s.e.App.SameVolume = func(string, string) bool { return false }
	drive := filepath.Join(s.e.Root, "GameVolume", "RimArcho")
	s.queue(items)
	s.passes(3)
	s.want("staged")
	if _, err := os.Stat(filepath.Join(drive, "steam-switch", "8100")); err != nil {
		t.Fatal(err)
	}
	if err := s.e.App.CancelSteamSwitch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(drive); !os.IsNotExist(err) {
		t.Fatal("left on the drive", err)
	}
	s.kept(items)
}

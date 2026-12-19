//go:build ((windows || linux) && amd64) || darwin

package steamworks

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

// Call-result ids (k_iSteamRemoteStorageCallbacks + n) of SubscribeItem / UnsubscribeItem.
const (
	cbSubscribed   = 1313 // RemoteStorageSubscribePublishedFileResult_t
	cbUnsubscribed = 1315 // RemoteStorageUnsubscribePublishedFileResult_t
	resultOK       = 1    // k_EResultOK
)

// flat is the part of the flat C API the worker uses.
type flat struct {
	dll                                                    *library
	runCallbacks, shutdown                                 proc
	subscribe, unsubscribe, itemState, completed, callRslt proc
	ugc, utils                                             uintptr
}

// Worker runs one action in this process (the `archo steam-worker` subcommand) and returns
// the exit code. The current folder must hold LibName and steam_appid.txt.
func Worker(action string, ids []uint64, w io.Writer) int {
	say := func(s string) { fmt.Fprintln(w, s) }
	if action != Subscribe && action != Unsubscribe && action != State && action != Download && action != Watch && action != Favorites && !IsVote(action) && !isFavorite(action) {
		say(ErrorLine("unknown action " + action))
		return 2
	}
	wd, _ := os.Getwd()
	f, err := load(filepath.Join(wd, LibName))
	if err != nil {
		say(ErrorLine(err.Error()))
		return 3
	}
	defer f.shutdown.Call()
	if action == Favorites || IsVote(action) || isFavorite(action) {
		return communityWorker(f, action, ids, w)
	}
	if action == Watch {
		download, err := f.dll.find("SteamAPI_ISteamUGC_DownloadItem")
		if err != nil {
			say(ErrorLine(err.Error()))
			return 3
		}
		info, err := f.dll.find("SteamAPI_ISteamUGC_GetItemDownloadInfo")
		if err != nil {
			say(ErrorLine(err.Error()))
			return 3
		}
		install, err := f.dll.find("SteamAPI_ISteamUGC_GetItemInstallInfo")
		if err != nil {
			say(ErrorLine(err.Error()))
			return 3
		}
		// The parent holds stdin open. EOF also stops the worker if the window crashes or exits.
		stopped := make(chan struct{})
		if os.Getenv("RIMARCHO_STEAM_WATCH_PIPE") == "1" {
			go func() { _, _ = io.Copy(io.Discard, os.Stdin); close(stopped) }()
		}
		watchDownloads(ids, w, downloadAPI{
			stopped: func() bool {
				select {
				case <-stopped:
					return true
				default:
					return false
				}
			},
			request:   func(id uint64) bool { ok, _, _ := download.Call(f.ugc, uintptr(id), 1); return ok&0xff != 0 },
			callbacks: func() { f.runCallbacks.Call() },
			sample: func(id uint64) (Progress, string) {
				var got, total, size uint64
				var stamp uint32
				var folder [32768]byte
				info.Call(f.ugc, uintptr(id), uintptr(unsafe.Pointer(&got)), uintptr(unsafe.Pointer(&total)))
				ok, _, _ := install.Call(f.ugc, uintptr(id), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&folder[0])), uintptr(len(folder)), uintptr(unsafe.Pointer(&stamp)))
				path := ""
				if ok&0xff != 0 {
					path = strings.TrimRight(string(folder[:]), "\x00")
				}
				return Progress{ID: id, Got: int64(got), Total: int64(total), State: f.state(id)}, path
			},
		}, watchClock{now: time.Now, sleep: time.Sleep})
		return 0
	}
	if action == Download {
		p, err := f.dll.find("SteamAPI_ISteamUGC_DownloadItem")
		if err != nil {
			say(ErrorLine(err.Error()))
			return 3
		}
		for _, id := range ids {
			ok, _, _ := p.Call(f.ugc, uintptr(id), 1)
			result := "ok"
			if ok&0xff == 0 {
				result = "failed:download"
			}
			say(ItemLine(id, result, f.state(id)))
		}
		say(DoneLine(action, len(ids)))
		return 0
	}
	clock := watchClock{now: time.Now, sleep: time.Sleep}
	// the subscription refresh that starting the API set off lands first (hold.go)
	settle(func() { f.runCallbacks.Call() }, clock, settleTime)
	if action == State {
		for _, id := range ids {
			say(StateLine(id, f.state(id)))
		}
		say(DoneLine(action, len(ids)))
		return 0
	}
	call, expect := f.subscribe, uintptr(cbSubscribed)
	if action == Unsubscribe {
		call, expect = f.unsubscribe, cbUnsubscribed
	}
	handles := make([]uint64, len(ids))
	for k, id := range ids {
		h, _, _ := call.Call(f.ugc, uintptr(id))
		handles[k] = uint64(h)
	}
	// Wait for every answer: at least 2 s, half a second an item, at most 15 s (as RimCrow).
	wait := min(max(2*time.Second, time.Duration(len(ids))*500*time.Millisecond), 15*time.Second)
	results := make([]string, len(ids))
	left := len(ids)
	for end := time.Now().Add(wait); left > 0 && time.Now().Before(end); {
		f.runCallbacks.Call()
		for k, h := range handles {
			if results[k] != "" || h == 0 {
				continue
			}
			if r, ok := f.result(h, expect); ok {
				results[k] = r
				left--
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Steam finishes its side of the call before the process goes (RimCrow waits the same),
	// and a late subscription refresh may turn an accepted change back: ask once more.
	accepted := make([]bool, len(ids))
	for k, r := range results {
		accepted[k] = r == "ok"
	}
	holdChanges(ids, accepted, action == Subscribe, holdAPI{
		state:     f.state,
		again:     func(id uint64) { call.Call(f.ugc, uintptr(id)) },
		callbacks: func() { f.runCallbacks.Call() },
	}, clock, holdTime)
	for k, id := range ids {
		st := f.state(id)
		r := results[k]
		switch {
		case handles[k] == 0:
			r = "failed:no-call"
		case r == "":
			// no answer in time: the item's state says whether it happened
			subscribed := st&ItemSubscribed != 0
			if subscribed == (action == Subscribe) {
				r = "ok"
			} else {
				r = "timeout"
			}
		}
		say(ItemLine(id, r, st))
	}
	say(DoneLine(action, len(ids)))
	return 0
}

func (f *flat) state(id uint64) uint32 {
	r, _, _ := f.itemState.Call(f.ugc, uintptr(id))
	return uint32(r)
}

// result reads a finished call: ok, failed:<EResult>, or not finished yet.
func (f *flat) result(h uint64, expect uintptr) (string, bool) {
	var failed byte
	done, _, _ := f.completed.Call(f.utils, uintptr(h), uintptr(unsafe.Pointer(&failed)))
	if done&0xff == 0 {
		return "", false
	}
	// { EResult m_eResult; PublishedFileId_t m_nPublishedFileId; }: pack_*.go
	var buf [subscribeResultSize]byte
	got, _, _ := f.callRslt.Call(f.utils, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), expect, uintptr(unsafe.Pointer(&failed)))
	if got&0xff == 0 || failed != 0 {
		return "failed:io", true
	}
	res := int32(uint32(buf[0]) | uint32(buf[1])<<8 | uint32(buf[2])<<16 | uint32(buf[3])<<24)
	if res == resultOK {
		return "ok", true
	}
	return fmt.Sprintf("failed:%d", res), true
}

// load opens the DLL, starts the Steam API and finds the interfaces. The accessors are
// versioned (SteamAPI_SteamUGC_v020 …): the first one the DLL has is taken.
func load(path string) (*flat, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("no %s in %s", LibName, filepath.Dir(path))
	}
	// a copy an earlier RimArcho made of an emulator's library is refused here too (valve.go)
	if err := CheckLib(path); err != nil {
		return nil, err
	}
	dll, err := openLibrary(path)
	if err != nil {
		return nil, fmt.Errorf("could not load %s: %v", path, err)
	}
	f := &flat{dll: dll}
	need := func(name string) proc {
		p, e := dll.find(name)
		if e != nil && err == nil {
			err = fmt.Errorf("%s has no %s (too old?)", LibName, name)
		}
		return p
	}
	f.runCallbacks, f.shutdown = need("SteamAPI_RunCallbacks"), need("SteamAPI_Shutdown")
	f.subscribe, f.unsubscribe = need("SteamAPI_ISteamUGC_SubscribeItem"), need("SteamAPI_ISteamUGC_UnsubscribeItem")
	f.itemState = need("SteamAPI_ISteamUGC_GetItemState")
	f.completed, f.callRslt = need("SteamAPI_ISteamUtils_IsAPICallCompleted"), need("SteamAPI_ISteamUtils_GetAPICallResult")
	if err != nil {
		return nil, err
	}
	if err := initAPI(dll); err != nil {
		return nil, err
	}
	if f.ugc = accessor(dll, "SteamAPI_SteamUGC_v", 25, 10, "SteamUGC"); f.ugc == 0 {
		f.shutdown.Call()
		return nil, fmt.Errorf("%s gave no ISteamUGC", LibName)
	}
	if f.utils = accessor(dll, "SteamAPI_SteamUtils_v", 12, 7, "SteamUtils"); f.utils == 0 {
		f.shutdown.Call()
		return nil, fmt.Errorf("%s gave no ISteamUtils", LibName)
	}
	return f, nil
}

// initAPI: SteamAPI_InitFlat (SDK 1.58 and later, 0 = OK, the reason in a buffer), else
// the older SteamAPI_Init (true = OK). The DLL of game build 1.7.4982 has only
// SteamAPI_Init, SteamUGC_v016 and SteamUtils_v010 (11 §2).
func initAPI(dll *library) error {
	const hint = "is Steam running and signed in?"
	if p, err := dll.find("SteamAPI_InitFlat"); err == nil {
		var msg [1024]byte
		r, _, _ := p.Call(uintptr(unsafe.Pointer(&msg[0])))
		if int32(r) != 0 {
			text := strings.TrimRight(string(msg[:]), "\x00")
			return fmt.Errorf("Steam API did not start (%d %s); %s", int32(r), text, hint)
		}
		return nil
	}
	p, err := dll.find("SteamAPI_Init")
	if err != nil {
		return fmt.Errorf("%s has neither SteamAPI_InitFlat nor SteamAPI_Init", LibName)
	}
	if r, _, _ := p.Call(); r&0xff == 0 {
		return fmt.Errorf("Steam API did not start; %s", hint)
	}
	return nil
}

func accessor(dll *library, prefix string, hi, lo int, plain string) uintptr {
	for v := hi; v >= lo; v-- {
		if p, err := dll.find(fmt.Sprintf("%s%03d", prefix, v)); err == nil {
			if r, _, _ := p.Call(); r != 0 {
				return r
			}
		}
	}
	if p, err := dll.find(plain); err == nil {
		r, _, _ := p.Call()
		return r
	}
	return 0
}

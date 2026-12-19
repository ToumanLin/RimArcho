//go:build ((windows || linux) && amd64) || darwin

package steamworks

import (
	"encoding/binary"
	"fmt"
	"io"
	"time"
	"unsafe"
)

// Call-result ids (k_iClientUGCCallbacks 3400 + n) and sizes of the vote calls. Both structs
// are { PublishedFileId_t; EResult; bool… }: 16 bytes with Windows' 8-byte packing and with
// Linux's 4-byte packing alike (the EResult at 8, the bools from 12).
const (
	cbFavorite = 3407 // UserFavoriteItemsListChanged_t { id; EResult; bool wasAddRequest }
	cbSetVote  = 3408 // SetUserItemVoteResult_t { id; EResult; bool m_bVoteUp }
	cbGetVote  = 3409 // GetUserItemVoteResult_t { id; EResult; bool up, down, skipped }
	voteSize   = 16
	voteWait   = 15 * time.Second
)

// communityWorker handles votes and favorites, one item after another (11 §2.4).
func communityWorker(f *flat, action string, ids []uint64, w io.Writer) int {
	say := func(s string) { fmt.Fprintln(w, s) }
	if err := signedIn(f); err != nil {
		say(ErrorLine(err.Error()))
		return 3
	}
	if action == Favorites {
		if err := f.listFavorites(w); err != nil {
			say(ErrorLine(err.Error()))
			return 3
		}
		return 0
	}
	name := "SteamAPI_ISteamUGC_GetUserItemVote"
	switch action {
	case FavoriteAdd:
		name = "SteamAPI_ISteamUGC_AddItemToFavorites"
	case FavoriteRemove:
		name = "SteamAPI_ISteamUGC_RemoveItemFromFavorites"
	case VoteUp, VoteDown:
		name = "SteamAPI_ISteamUGC_SetUserItemVote"
	}
	call, err := f.dll.find(name)
	if err != nil {
		say(ErrorLine(LibName + " has no " + name + " (too old?)"))
		return 3
	}
	for _, id := range ids {
		var h uintptr
		cb := uintptr(cbGetVote)
		if isFavorite(action) {
			cb = cbFavorite
			h, _, _ = call.Call(f.ugc, uintptr(AppID), uintptr(id))
		} else if action == VoteGet {
			h, _, _ = call.Call(f.ugc, uintptr(id))
		} else {
			cb = cbSetVote
			h, _, _ = call.Call(f.ugc, uintptr(id), uintptr(boolNumber(action == VoteUp)))
		}
		v := ItemVote{ID: id, Result: "failed:no-call", Vote: None}
		if h != 0 {
			v = f.waitCommunity(uint64(h), cb, id, action)
		}
		if isFavorite(action) {
			say(ItemLine(id, v.Result, 0))
		} else {
			say(VoteLine(v))
		}
	}
	say(DoneLine(action, len(ids)))
	return 0
}

// waitCommunity pumps callbacks until the call's result arrives or voteWait passes.
func (f *flat) waitCommunity(h uint64, cb uintptr, id uint64, action string) ItemVote {
	v := ItemVote{ID: id, Result: "timeout", Vote: None}
	for end := time.Now().Add(voteWait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		f.runCallbacks.Call()
		var failed byte
		done, _, _ := f.completed.Call(f.utils, uintptr(h), uintptr(unsafe.Pointer(&failed)))
		if done&0xff == 0 {
			continue
		}
		var b [voteSize]byte
		got, _, _ := f.callRslt.Call(f.utils, uintptr(h), uintptr(unsafe.Pointer(&b[0])), voteSize, cb, uintptr(unsafe.Pointer(&failed)))
		if got&0xff == 0 || failed != 0 {
			v.Result = "failed:io"
			return v
		}
		return communityReply(b, id, action)
	}
	return v
}

func communityReply(b [voteSize]byte, id uint64, action string) ItemVote {
	v := ItemVote{ID: id, Result: "failed:mismatch", Vote: None}
	if binary.LittleEndian.Uint64(b[:8]) != id || (isFavorite(action) && b[12] != byte(boolNumber(action == FavoriteAdd))) {
		return v
	}
	if res := int32(binary.LittleEndian.Uint32(b[8:12])); res != resultOK {
		v.Result = fmt.Sprintf("failed:%d", res)
		return v
	}
	v.Result = "ok"
	switch action {
	case VoteGet:
		v.Vote = voteOf(b[12] != 0, b[13] != 0)
	case VoteUp:
		v.Vote = Up
	case VoteDown:
		v.Vote = Down
	}
	return v
}

// signedIn fails unless Steam has a user connected to Steam: Offline when one is signed in
// but not connected (BLoggedOn false with a Steam ID: offline mode), NotSignedIn otherwise.
func signedIn(f *flat) error {
	user := accessor(f.dll, "SteamAPI_SteamUser_v", 25, 17, "SteamUser")
	loggedOn, err := f.dll.find("SteamAPI_ISteamUser_BLoggedOn")
	if err != nil || user == 0 {
		return fmt.Errorf("%s", NotSignedIn)
	}
	if ok, _, _ := loggedOn.Call(user); ok&0xff != 0 {
		return nil
	}
	if id, err := f.dll.find("SteamAPI_ISteamUser_GetSteamID"); err == nil {
		if sid, _, _ := id.Call(user); sid != 0 {
			return fmt.Errorf("%s", Offline)
		}
	}
	return fmt.Errorf("%s", NotSignedIn)
}

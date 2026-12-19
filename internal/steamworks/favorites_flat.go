//go:build ((windows || linux) && amd64) || darwin

package steamworks

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"
	"unsafe"
)

// ISteamUGC::CreateQueryUserUGCRequest uses the low 32 bits of the signed-in
// Steam ID. Query only RimWorld items, excluding guides and collections.
func (f *flat) listFavorites(w io.Writer) error {
	user := accessor(f.dll, "SteamAPI_SteamUser_v", 25, 17, "SteamUser")
	getID, err := f.dll.find("SteamAPI_ISteamUser_GetSteamID")
	if err != nil {
		return err
	}
	sid, _, _ := getID.Call(user)
	if uint32(sid) == 0 {
		return errors.New(NotSignedIn)
	}
	var create, send, get, release proc
	for name, target := range map[string]*proc{"CreateQueryUserUGCRequest": &create, "SendQueryUGCRequest": &send, "GetQueryUGCResult": &get, "ReleaseQueryUGCRequest": &release} {
		*target, err = f.dll.find("SteamAPI_ISteamUGC_" + name)
		if err != nil {
			return err
		}
	}
	end := time.Now().Add(34 * time.Second)
	items, err := favoritePages(func(page int) ([]Favorite, int, error) {
		current, _, _ := getID.Call(user)
		if current != sid {
			return nil, 0, errors.New("Steam account changed")
		}
		q, _, _ := create.Call(f.ugc, uintptr(uint32(sid)), 5, 0, 0, AppID, AppID, uintptr(page))
		if q == ^uintptr(0) {
			return nil, 0, errors.New("Steam refused the favorites query")
		}
		defer release.Call(f.ugc, q)
		h, _, _ := send.Call(f.ugc, q)
		// SteamUGCQueryCompleted_t: handle, result, returned, total, cached,
		// cursor[256]. Both packing conventions round 277 bytes up to 280.
		b, err := f.waitWorkshopCall(uint64(h), 3401, 280, time.Until(end), nil)
		if err != nil {
			return nil, 0, err
		}
		le := binary.LittleEndian
		n, total := int(le.Uint32(b[12:])), int(le.Uint32(b[16:]))
		if le.Uint64(b) != uint64(q) || le.Uint32(b[8:]) != resultOK || n > 50 {
			return nil, 0, errors.New("invalid Steam favorites response")
		}
		rows := make([]Favorite, 0, n)
		for i := 0; i < n; i++ {
			// SteamUGCDetails_t: reserve room for the entire structure. Only
			// consume the common fixed prefix through m_rgchTitle[129].
			var data [16384]byte
			ok, _, _ := get.Call(f.ugc, q, uintptr(i), uintptr(unsafe.Pointer(&data[0])))
			if ok&255 == 0 || le.Uint32(data[8:]) != resultOK || le.Uint32(data[20:]) != AppID {
				return nil, 0, errors.New("could not read a Steam favorite")
			}
			title, _, _ := bytes.Cut(data[24:153], []byte{0})
			rows = append(rows, Favorite{ID: strconv.FormatUint(le.Uint64(data[:]), 10), Title: string(title)})
		}
		return rows, total, nil
	})
	if err != nil {
		return err
	}
	current, _, _ := getID.Call(user)
	if current != sid {
		return errors.New("Steam account changed")
	}
	for _, item := range items {
		b, _ := json.Marshal(item)
		fmt.Fprintln(w, "FAVORITE", string(b))
	}
	fmt.Fprintln(w, DoneLine(Favorites, len(items)))
	return nil
}

func favoritePages(fetch func(int) ([]Favorite, int, error)) ([]Favorite, error) {
	items := []Favorite{}
	seen := map[string]bool{}
	expected := -1
	for page := 1; page <= 1000; page++ {
		rows, total, err := fetch(page)
		if err != nil {
			return nil, err
		}
		if expected < 0 {
			expected = total
		}
		if total != expected || len(items)+len(rows) > total || len(rows) > 50 {
			return nil, errors.New("Steam favorites changed while reading")
		}
		for _, item := range rows {
			if seen[item.ID] || item.ID == "0" || item.ID == "" {
				return nil, errors.New("inconsistent Steam favorites")
			}
			seen[item.ID] = true
			items = append(items, item)
		}
		if len(items) == total {
			return items, nil
		}
		if len(rows) != 50 {
			break
		}
	}
	return nil, errors.New("incomplete Steam favorites list")
}

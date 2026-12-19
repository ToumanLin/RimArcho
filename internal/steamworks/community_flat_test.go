//go:build ((windows || linux) && amd64) || darwin

package steamworks

import (
	"strconv"
	"testing"
)

// TestRule11FavoriteReceipt: match both the Workshop item and add/remove flag
// of UserFavoriteItemsListChanged_t and require EResult OK (11 §2.4).
func TestRule11FavoriteReceipt(t *testing.T) {
	b := [voteSize]byte{0: 42, 8: 1, 12: 1}
	if communityReply(b, 42, FavoriteAdd).Result != "ok" || communityReply(b, 41, FavoriteAdd).Result == "ok" || communityReply(b, 42, FavoriteRemove).Result == "ok" {
		t.Fatal("bad add match")
	}
	b[12] = 0
	if communityReply(b, 42, FavoriteRemove).Result != "ok" {
		t.Fatal("bad remove match")
	}
	b[8] = 15
	if communityReply(b, 42, FavoriteRemove).Result != "failed:15" {
		t.Fatal("bad result")
	}
}

// TestRule11FavoritesPages: return all pages or no snapshot, never a
// truncated list that could mark a favorite absent (11 §2.4).
func TestRule11FavoritesPages(t *testing.T) {
	page := make([]Favorite, 50)
	for i := range page {
		page[i].ID = strconv.Itoa(i + 1)
	}
	rows, err := favoritePages(func(n int) ([]Favorite, int, error) {
		if n == 1 {
			return page, 51, nil
		}
		return []Favorite{{ID: "51"}}, 51, nil
	})
	if err != nil || len(rows) != 51 {
		t.Fatal(rows, err)
	}
	for _, next := range [][]Favorite{nil, {{ID: "1"}}} {
		if rows, err = favoritePages(func(n int) ([]Favorite, int, error) {
			if n == 1 {
				return page, 51, nil
			}
			return next, 51, nil
		}); err == nil || rows != nil {
			t.Fatal("incomplete snapshot accepted")
		}
	}
}

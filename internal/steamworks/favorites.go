package steamworks

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

const Favorites = "favorites"

type Favorite struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Only expose a complete list. No account identifier crosses the worker boundary.
func ParseFavorites(out string) ([]Favorite, error) {
	items := []Favorite{}
	seen := map[string]bool{}
	done := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ERROR ") {
			return nil, errors.New(strings.TrimPrefix(line, "ERROR "))
		}
		if strings.HasPrefix(line, "DONE ") {
			if done || line != DoneLine(Favorites, len(items)) {
				return nil, errors.New("invalid Steam favorites count")
			}
			done = true
		}
		if raw, ok := strings.CutPrefix(line, "FAVORITE "); ok {
			var item Favorite
			if done || json.Unmarshal([]byte(raw), &item) != nil || seen[item.ID] {
				return nil, errors.New("invalid Steam favorite")
			}
			id, err := strconv.ParseUint(item.ID, 10, 64)
			if err != nil || id == 0 || strconv.FormatUint(id, 10) != item.ID {
				return nil, fmt.Errorf("invalid Workshop favorite ID")
			}
			item.Title = strings.Map(func(c rune) rune {
				if unicode.IsControl(c) {
					return ' '
				}
				return c
			}, item.Title)
			items = append(items, item)
			seen[item.ID] = true
		}
	}
	if !done {
		return nil, errors.New("Steam did not finish reading favorites")
	}
	return items, nil
}

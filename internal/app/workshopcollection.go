package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type collectionRunner func(context.Context, string, string, []string, string, uint64, string, func(connectorEvent)) error

func collectionRequest(action, first, child string) ([]string, string, error) {
	title := ""
	refs := []string{first, child}
	switch action {
	case "create":
		title = strings.TrimSpace(first)
		if title == "" || len(title) > 100 || !utf8.ValidString(title) || strings.IndexFunc(title, unicode.IsControl) >= 0 {
			return nil, "", errors.New("give a collection title of 1 to 100 UTF-8 bytes without control characters")
		}
		refs = refs[1:]
	case "add", "remove":
	default:
		return nil, "", errors.New("use create, add or remove")
	}
	for i, s := range refs {
		refs[i] = strings.TrimPrefix(s, "ws:")
	}
	ids, err := workshopIDs(refs)
	if err != nil {
		return nil, "", err
	}
	if len(ids) != len(refs) {
		return nil, "", errors.New("collection and child must differ")
	}
	return ids, title, nil
}

// ChangeWorkshopCollection never edits the player's local plan or Steam
// subscriptions. A failed second step returns the new private collection URL.
func (a *App) ChangeWorkshopCollection(ctx context.Context, action, first, child string) (string, bool, error) {
	ids, title, err := collectionRequest(action, first, child)
	if err != nil {
		return "", false, err
	}
	helper, err := a.playerConnector()
	if err != nil {
		return "", false, err
	}
	dir, err := os.MkdirTemp(filepath.Dir(helper), ".collection-")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(dir)
	return runCollectionChange(a.playerContext(ctx), connectorAction, helper, dir, action, ids, title)
}

func runCollectionChange(ctx context.Context, run collectionRunner, helper, dir, action string, ids []string, title string) (string, bool, error) {
	parent := ids[0]
	if action == "create" {
		parent = ""
	}
	var confirmed, changed, bad bool
	err := run(ctx, helper, dir, ids, "collection-"+action, 0, title, func(e connectorEvent) {
		if e.Stage == "login" {
			return
		}
		id := strconv.FormatUint(e.ID, 10)
		if e.ID == 0 || e.ID == ^uint64(0) || confirmed {
			bad = true
			return
		}
		if e.Stage == "created" && action == "create" && parent == "" && id != ids[0] {
			parent = id
			return
		}
		if id != parent || e.Stage != "changed" && (e.Stage != "unchanged" || action == "create") {
			bad = true
			return
		}
		confirmed = true
		changed = e.Stage == "changed"
	})
	if err != nil || !confirmed || bad {
		var failure *accountFailure
		if errors.As(err, &failure) && !confirmed && (action != "create" || parent == "") {
			return "", false, failure
		}
		if action == "create" && parent != "" {
			return workshopURL(parent), false, fmt.Errorf("private collection created, item not confirmed: check %s before retrying", workshopURL(parent))
		}
		return "", false, errors.New("Steam did not confirm the collection change; check your Workshop collections before retrying")
	}
	return workshopURL(parent), changed, nil
}

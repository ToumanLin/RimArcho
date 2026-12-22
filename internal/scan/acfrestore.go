package scan

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/vdf"
)

// RestoreInstalled inserts only verified subscriptions into an empty installed
// object. The current Details list, not a saved Subscribed flag, is authoritative.
func RestoreInstalled(raw []byte, entries map[string]ACFItem) ([]byte, error) {
	return insertInstalled(raw, entries, false)
}

// SeedInstalled adds installation records without creating subscriptions.
// Each ID must be absent from both lists in an idle, populated workshop.
func SeedInstalled(raw []byte, entries map[string]ACFItem) ([]byte, error) {
	return insertInstalled(raw, entries, true)
}

// ErrWorkshopPending: Steam has Workshop items of the game to update or download.
var ErrWorkshopPending = errors.New("workshop update pending or unknown")

// CanSeed says why raw cannot take installation records at all (nil: it can). It wraps
// ErrWorkshopPending when Steam only has to finish its Workshop work first.
func CanSeed(raw []byte) error {
	// an ID Steam never gives an item: only the list itself can refuse it
	probe := ACFItem{Manifest: "1", Size: 1, TimeUpdated: 1}
	_, err := SeedInstalled(raw, map[string]ACFItem{"18446744073709551614": probe})
	return err
}

func insertInstalled(raw []byte, entries map[string]ACFItem, seed bool) ([]byte, error) {
	if len(entries) == 0 || bytes.IndexByte(raw, 0) >= 0 {
		return nil, errors.New("empty restoration or invalid ACF")
	}
	doc, err := vdf.Parse(raw)
	if err != nil {
		return nil, err
	}
	root := doc.Get("AppWorkshop")
	installed := root.Get("WorkshopItemsInstalled")
	details := root.Get("WorkshopItemDetails")
	if len(doc.Children) != 1 || root.Str("appid") != "294100" || installed == nil || installed.Children == nil || details == nil || details.Children == nil {
		return nil, errors.New("expected RimWorld workshop with details and installed objects")
	}
	if seed {
		// Without details ParseACF treats every installed item as subscribed.
		if len(installed.Children) == 0 || len(details.Children) == 0 {
			return nil, errors.New("expected populated workshop lists")
		}
		for _, flag := range []string{"NeedsUpdate", "NeedsDownload"} {
			if root.Get(flag) != nil && root.Str(flag) != "0" {
				return nil, ErrWorkshopPending
			}
		}
		for _, item := range installed.Children {
			if _, exists := entries[item.Key]; exists || !restoreNumber(item.Key) || item.Children == nil {
				return nil, fmt.Errorf("existing or invalid workshop installation %q", item.Key)
			}
		}
	} else if len(installed.Children) != 0 {
		return nil, errors.New("expected empty installed object")
	}
	ordinal, count := 0, 0
	if err := checkRestoreKeys(doc, installed, &count, &ordinal); err != nil {
		return nil, err
	}
	subscriptions := make(map[string]string, len(details.Children))
	for _, item := range details.Children {
		if !restoreNumber(item.Key) || item.Children == nil {
			return nil, errors.New("invalid workshop detail")
		}
		subscriptions[item.Key] = item.Str("manifest")
	}
	nl := "\n"
	if bytes.Contains(raw, []byte("\r\n")) {
		nl = "\r\n"
	}
	var block bytes.Buffer
	for _, id := range slices.Sorted(maps.Keys(entries)) {
		it := entries[id]
		manifest, listed := subscriptions[id]
		if !restoreNumber(id) || !restoreNumber(it.Manifest) || it.Size <= 0 || it.TimeUpdated <= 0 ||
			(seed && listed) || (!seed && manifest != it.Manifest) {
			return nil, fmt.Errorf("invalid or unmatched workshop entry %q", id)
		}
		fmt.Fprintf(&block, "%s\t\t%q%s\t\t{%s\t\t\t\"manifest\"\t\t%q%s\t\t\t\"size\"\t\t\"%d\"%s\t\t\t\"timeupdated\"\t\t\"%d\"%s\t\t}", nl, id, nl, nl, it.Manifest, nl, it.Size, nl, it.TimeUpdated, nl)
	}
	pos := restoreOpening(raw, ordinal)
	if pos < 0 {
		return nil, errors.New("missing installed opening brace")
	}
	if !bytes.HasPrefix(raw[pos:], []byte(nl)) {
		block.WriteString(nl + "\t")
	}
	return bytes.Join([][]byte{raw[:pos], block.Bytes(), raw[pos:]}, nil), nil
}

func restoreNumber(s string) bool {
	n, err := strconv.ParseUint(s, 10, 64)
	return err == nil && n > 0 && s[0] != '0'
}

// Count object openings in document order, rejecting duplicate keys before
// relying on the parser's first-match lookups.
func checkRestoreKeys(node, target *vdf.Node, count, ordinal *int) error {
	seen := make(map[string]bool)
	for _, child := range node.Children {
		key := strings.ToUpper(child.Key)
		if key == "" || seen[key] {
			return fmt.Errorf("ambiguous workshop key %q", child.Key)
		}
		seen[key] = true
		if child.Children != nil {
			*count++
			if child == target {
				*ordinal = *count
			}
			if err := checkRestoreKeys(child, target, count, ordinal); err != nil {
				return err
			}
		}
	}
	return nil
}

// Mirror vdf.Parse token boundaries so braces in comments and strings never count.
var restoreToken = regexp.MustCompile(`^(?:[ \t\r\n]+|//[^\n]*|"(?:[^"\\]|\\(?s:.))*"|[^ \t\r\n{}"]+|[{}])`)

func restoreOpening(raw []byte, ordinal int) int {
	rest := bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	for len(rest) > 0 {
		token := restoreToken.Find(rest)
		if len(token) == 0 {
			return -1
		}
		rest = rest[len(token):]
		if token[0] == '{' {
			ordinal--
			if ordinal == 0 {
				return len(raw) - len(rest)
			}
		}
	}
	return -1
}

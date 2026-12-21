package scan

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/ToumanLin/RimArcho/internal/vdf"
)

// ACFItem is the Steam client's record of one workshop item.
type ACFItem struct {
	Installed   bool
	Manifest    string
	TimeUpdated int64
	Size        int64
	Subscribed  bool
}

// ACF is the parsed appworkshop_294100.acf of one workshop content root.
type ACF struct {
	HasDetails bool
	Emptied    bool // explicit empty installation block with retained subscription details
	AppID      string
	Path       string
	Items      map[string]*ACFItem
	// NeedsUpdate, NeedsDownload: the manifest's own flags, set while Steam has Workshop
	// items of this game to update or download (GitHub #67).
	NeedsUpdate, NeedsDownload bool
}

// ACFPathFor returns the ACF file belonging to a content root
// (…/steamapps/workshop/content/294100 → …/steamapps/workshop/appworkshop_294100.acf).
func ACFPathFor(contentRoot string) string {
	app := filepath.Base(filepath.Clean(contentRoot))
	return filepath.Join(filepath.Dir(filepath.Dir(filepath.Clean(contentRoot))), "appworkshop_"+app+".acf")
}

// ReadACF loads the workshop manifest; it returns nil if the file is absent or unreadable.
// WorkshopItemDetails is the subscription list: an item counts as subscribed when it is
// listed there. On unsubscribing, the Steam client drops the item from WorkshopItemDetails
// at once but keeps it under WorkshopItemsInstalled while its folder stays on disk (VM
// 2026-11-22: 1,299 installed, 1,297 in Details, the two missing ones just unsubscribed), so
// an item only installed is residue. A manifest without any WorkshopItemDetails entry falls
// back to WorkshopItemsInstalled.
func ReadACF(contentRoot string) *ACF {
	a, _ := readACF(contentRoot)
	return a
}

// errACF reports a manifest that exists but has no AppWorkshop section (Steam may be rewriting it).
var errACF = errors.New("workshop manifest has no AppWorkshop section")

// readACF is ReadACF that tells an absent manifest (nil, nil) from an unreadable one (nil, error).
func readACF(contentRoot string) (*ACF, error) {
	p := ACFPathFor(contentRoot)
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseACF(p, b)
}

// ParseACF reads a single snapshot so a recovery preview and its write guard agree.
func ParseACF(p string, b []byte) (*ACF, error) {
	n, err := vdf.Parse(b)
	if err != nil {
		return nil, err
	}
	root := n.Get("AppWorkshop")
	if root == nil {
		return nil, errACF
	}
	a := &ACF{Path: p, Items: map[string]*ACFItem{}, NeedsUpdate: flagSet(root.Str("NeedsUpdate")), NeedsDownload: flagSet(root.Str("NeedsDownload"))}
	item := func(id string) *ACFItem {
		it := a.Items[id]
		if it == nil {
			it = &ACFItem{}
			a.Items[id] = it
		}
		return it
	}
	details := kids(root.Get("WorkshopItemDetails"))
	installed := root.Get("WorkshopItemsInstalled")
	a.HasDetails = len(details) > 0
	a.AppID = root.Str("appid")
	a.Emptied = a.AppID == "294100" && installed != nil && installed.Children != nil && len(installed.Children) == 0 && len(details) > 0
	for _, c := range kids(installed) {
		it := item(c.Key)
		it.Installed = true
		it.Subscribed = len(details) == 0
		it.Manifest = c.Str("manifest")
		it.TimeUpdated, _ = strconv.ParseInt(c.Str("timeupdated"), 10, 64)
		it.Size, _ = strconv.ParseInt(c.Str("size"), 10, 64)
	}
	for _, c := range details {
		it := item(c.Key)
		it.Subscribed = true
		if it.Manifest == "" {
			it.Manifest = c.Str("manifest")
		}
		if it.TimeUpdated == 0 {
			it.TimeUpdated, _ = strconv.ParseInt(c.Str("timeupdated"), 10, 64)
		}
	}
	return a, nil
}

// flagSet reads a manifest flag: "0" or absent is off.
func flagSet(v string) bool { return v != "" && v != "0" }

func kids(n *vdf.Node) []*vdf.Node {
	if n == nil {
		return nil
	}
	return n.Children
}

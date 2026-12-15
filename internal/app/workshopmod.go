package app

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/updatechannel"
	"github.com/ToumanLin/RimArcho/internal/workshoppublish"
)

// Publishing a player's own Mod (13 §4.4). A preview reads and hashes the Mod's files where
// they are; a publish copies them first, so what Steam reads is what the token was
// compared with. A preview needs neither the store nor a Game Config.

// ModPublishOptions is what the player chose; nil or empty fields take the defaults.
type ModPublishOptions struct {
	Folder     string
	Item       uint64 // update this item; 0: the Mod's own
	New        bool
	Exclude    []string
	Note       string
	Visibility *uint32
	// Description: "" is About.xml's on a first publish, Steam's current one on an update.
	// DescriptionZh and DescriptionKo also set the Simplified Chinese and Korean title and description.
	Description, DescriptionZh, DescriptionKo string
	Preview                                   string // an image file; "" is the Mod's About/Preview.png
}

// ModPublishPlan is what would be sent. First: the item's first publish, also when an
// earlier one created the item and then failed.
type ModPublishPlan struct {
	Item    *workshoppublish.ModItem
	Request steamworks.PublishRequest // Content and Preview are set only for the publish itself
	First   bool
	Preview *workshoppublish.ModFile // the page image; nil leaves Steam's
	// Token is a hash of the upload and every field sent. It says that a publish equals a
	// preview, not that anyone agreed to it.
	Token string
}

// ModPublishResult is a finished publish. IDUnsaved says why a new ID is not in the Mod.
type ModPublishResult struct {
	Plan      *ModPublishPlan
	ID        uint64
	Legal     bool
	IDUnsaved error
}

// ErrModPublishChanged: the confirmation does not match what would be sent now.
var ErrModPublishChanged = errors.New("nothing was sent and Steam was not contacted: the token does not match what would be published now (the Mod's files, the target item or a field changed, or the token is from another preview); preview again and have the new preview approved")

// PreviewModPublish works out a publish. It writes nothing and contacts nobody.
func (a *App) PreviewModPublish(o ModPublishOptions) (*ModPublishPlan, error) {
	return a.modPublishPlan(o, "")
}

// modPublishPlan is the one place a publish is worked out. dir, when set, receives the
// copies: content/ and, for a separate image, preview.<ext>.
func (a *App) modPublishPlan(o ModPublishOptions, dir string) (*ModPublishPlan, error) {
	records, err := a.publishRecords()
	if err != nil {
		return nil, err
	}
	stage := ""
	if dir != "" {
		stage = filepath.Join(dir, "content")
	}
	item, err := workshoppublish.ReadMod(o.Folder, stage, workshoppublish.ModOptions{ID: o.Item, New: o.New, Exclude: o.Exclude,
		Known: func(source string) uint64 { return recordFor(records, source) }})
	if err != nil {
		return nil, err
	}
	if strconv.FormatUint(item.ID, 10) == updatechannel.MonitorWorkshopItem {
		return nil, errors.New("this is Archo Monitor's Workshop item; its releases use archo monitor publish (maintainer)")
	}
	if _, steam := selfupdate.InWorkshopFolder(item.Source); steam && item.ID == 0 {
		return nil, errors.New("this folder is Steam's copy of a Workshop item, where RimArcho never writes an item ID; make the first publish from your own Mod folder")
	} else if steam {
		item.Warnings = append(item.Warnings, "this folder is Steam's copy of a Workshop item, which Steam can replace at any time; publish from your own Mod folder")
	}
	unfinished := func(r publishRecord) bool { return r.ID == item.ID && !r.Published }
	p := &ModPublishPlan{Item: item, First: item.ID == 0 || slices.ContainsFunc(records, unfinished)}
	p.Request = steamworks.PublishRequest{ID: item.ID, Content: stage, IDFile: item.IDFile, Version: "mod", Title: item.Title,
		Tags: item.Tags, Note: o.Note, Visibility: o.Visibility, Description: o.Description}
	for _, t := range []steamworks.PublishTranslation{{Language: "schinese", Description: o.DescriptionZh}, {Language: "koreana", Description: o.DescriptionKo}} {
		if t.Description != "" {
			p.Request.Translations = append(p.Request.Translations, t)
		}
	}
	if p.First {
		if err := p.firstDefaults(); err != nil {
			return nil, err
		}
	}
	// JSON would replace invalid UTF-8 on the way to the worker, after the token was compared.
	for _, s := range []string{p.Request.Note, p.Request.Description, o.DescriptionZh, o.DescriptionKo} {
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return nil, errors.New("the change note and descriptions must be UTF-8 text without NUL characters")
		}
	}
	if err := p.pageImage(o.Preview, dir); err != nil {
		return nil, err
	}
	p.Token, err = p.token()
	return p, err
}

// firstDefaults: private, with About.xml's description, unless given.
func (p *ModPublishPlan) firstDefaults() error {
	if p.Request.Visibility == nil {
		private := uint32(steamworks.VisibilityPrivate)
		p.Request.Visibility = &private
	}
	if p.Request.Description == "" {
		d := p.Item.Description
		if len(d) > steamworks.DescriptionMax {
			return fmt.Errorf("the description in About.xml is %d bytes and Steam allows at most %d: pass a file with a shorter one with --description", len(d), steamworks.DescriptionMax)
		}
		p.Request.Description = d
	}
	return nil
}

// pageImage reads the Workshop page's image, and copies a separate one into dir.
func (p *ModPublishPlan) pageImage(file, dir string) error {
	if file == "" {
		in := p.Item.Preview
		if in == nil {
			return nil
		}
		if in.Size >= workshoppublish.PreviewMax {
			return fmt.Errorf("%s must be smaller than 1 MB to be the Workshop page's image: pass a smaller image with --preview", in.Path)
		}
		p.Preview = in
		if dir != "" {
			p.Request.Preview = filepath.Join(p.Request.Content, filepath.FromSlash(in.Path))
		}
		return nil
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, workshoppublish.PreviewMax))
	if err != nil {
		return err
	}
	if len(b) >= workshoppublish.PreviewMax {
		return errors.New("the Workshop page's image must be smaller than 1 MB")
	}
	sum := sha256.Sum256(b)
	p.Preview = &workshoppublish.ModFile{Path: file, Size: int64(len(b)), SHA256: hex.EncodeToString(sum[:])}
	if dir == "" {
		return nil
	}
	p.Request.Preview = filepath.Join(dir, "preview"+strings.ToLower(filepath.Ext(file)))
	return os.WriteFile(p.Request.Preview, b, 0o644)
}

// token hashes the target, the source folder, every uploaded file and every field sent.
// The staging paths differ on every run and are left out; the bytes behind them are in.
func (p *ModPublishPlan) token() (string, error) {
	r := p.Request
	r.Content, r.Preview = "", ""
	image := ""
	if p.Preview != nil {
		image = strings.ToLower(filepath.Ext(p.Preview.Path)) + " " + p.Preview.SHA256
	}
	b, err := json.Marshal(struct {
		Format  int
		First   bool
		Source  string
		Request steamworks.PublishRequest
		Image   string
		Files   []workshoppublish.ModFile
	}{1, p.First, p.Item.Source, r, image, p.Item.Files})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16]), nil
}

// PublishMod publishes what the preview with this token showed. It works everything out
// again on private copies, and starts the Steam worker only when the result is the same.
func (a *App) PublishMod(ctx context.Context, o ModPublishOptions, token string, progress func(string)) (*ModPublishResult, error) {
	if !steamworks.Supported && a.SteamWorkerStream == nil && a.SteamWorker == nil {
		return nil, errors.New("publishing works only on 64-bit Windows, Linux or macOS, with Steam running and signed in; on this system you can only preview")
	}
	dir, err := os.MkdirTemp("", "archo-workshop-mod-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	p, err := a.modPublishPlan(o, dir)
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(p.Token), []byte(token)) != 1 {
		return nil, ErrModPublishChanged
	}
	if p.Request.ID == 0 {
		if err := a.readyToCreate(p); err != nil {
			return nil, err
		}
		defer removeEmpty(p.Item.IDFile)
	}
	res := &ModPublishResult{Plan: p}
	run := &publishRun{created: func(id uint64) error {
		return a.setPublishRecord(publishRecord{ID: id, Folder: p.Item.Source})
	}}
	res.ID, res.Legal, err = a.workshopPublish(ctx, p.Request, progress, run)
	if res.ID == 0 {
		if run.uncertain {
			err = fmt.Errorf("%w. Steam gave no item ID but may have created an empty item: look at your Workshop items on Steam, and if it is there, publish to it with --item <id> instead of --new-item", err)
		}
		return nil, err
	}
	recordErr := a.settlePublish(p, res, run)
	if err != nil {
		if res.IDUnsaved != nil {
			err = fmt.Errorf("%w; item %d's ID could not be saved in the Mod (%w): write %d in About/PublishedFileId.txt, or pass --item %d, to update it", err, res.ID, res.IDUnsaved, res.ID, res.ID)
		}
		return nil, errors.Join(err, recordErr)
	}
	res.IDUnsaved = errors.Join(res.IDUnsaved, recordErr)
	return res, nil
}

// readyToCreate checks that a new ID can be kept, in the Mod and in RimArcho's record,
// before Steam creates anything.
func (a *App) readyToCreate(p *ModPublishPlan) error {
	if err := a.updatePublishRecords(func(rs []publishRecord) []publishRecord { return rs }); err != nil {
		return fmt.Errorf("nothing was sent: a new item's ID could not be recorded: %w", err)
	}
	f, err := os.OpenFile(p.Item.IDFile, os.O_WRONLY|os.O_CREATE, 0o644)
	if err == nil {
		err = f.Close()
	}
	if err != nil {
		return fmt.Errorf("nothing was sent: a new item's ID could not be saved: %w", err)
	}
	return nil
}

// removeEmpty removes the ID file readyToCreate made when no ID reached it.
func removeEmpty(path string) {
	if fi, err := os.Lstat(path); err == nil && fi.Mode().IsRegular() && fi.Size() == 0 {
		_ = os.Remove(path)
	}
}

// settlePublish saves the ID of an item this publish, or an unfinished earlier one, created,
// and updates its record. A first publish that failed stays one, so that the retry sends
// the first publish's defaults; the record also names the item until its ID is in the Mod.
func (a *App) settlePublish(p *ModPublishPlan, res *ModPublishResult, run *publishRun) error {
	records, err := a.publishRecords()
	if err != nil {
		return err
	}
	if !p.First && recordFor(records, p.Item.Source) != res.ID {
		return nil // an ordinary update
	}
	if have, err := workshoppublish.ReadID(p.Item.IDFile); err != nil {
		res.IDUnsaved = err
	} else if have == 0 {
		res.IDUnsaved = workshoppublish.WriteID(p.Item.IDFile, res.ID)
	}
	published := run.published || !p.First
	if published && res.IDUnsaved == nil {
		return a.updatePublishRecords(func(rs []publishRecord) []publishRecord {
			return slices.DeleteFunc(rs, func(r publishRecord) bool { return r.ID == res.ID })
		})
	}
	return a.setPublishRecord(publishRecord{ID: res.ID, Folder: p.Item.Source, Published: published})
}

// publishRecord is an item a first publish created, kept until its content is on Steam and
// its ID is in the Mod's folder (02 §1).
type publishRecord struct {
	ID        uint64 `json:"id"`
	Folder    string `json:"folder"`
	Published bool   `json:"published,omitempty"` // only the ID is unsaved
}

// The record is a file, not a database row: a preview of a folder must see it without
// opening the database.
func (a *App) publishRecordsFile() string { return filepath.Join(a.Home, "workshop-publish.json") }

func (a *App) publishRecords() ([]publishRecord, error) {
	if a.Home == "" {
		return nil, nil // a preview where no data folder can be located
	}
	b, err := os.ReadFile(a.publishRecordsFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rs []publishRecord
	// Forgetting an unfinished item could create it twice, so a bad file is an error.
	if err := json.Unmarshal(b, &rs); err != nil {
		return nil, fmt.Errorf("%s: %w", a.publishRecordsFile(), err)
	}
	return rs, nil
}

func recordFor(rs []publishRecord, folder string) uint64 {
	for _, r := range rs {
		if samePublishFolder(r.Folder, folder) {
			return r.ID
		}
	}
	return 0
}

func samePublishFolder(a, b string) bool {
	return a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b)
}

func (a *App) setPublishRecord(rec publishRecord) error {
	return a.updatePublishRecords(func(rs []publishRecord) []publishRecord {
		rs = slices.DeleteFunc(rs, func(r publishRecord) bool {
			return r.ID == rec.ID || samePublishFolder(r.Folder, rec.Folder)
		})
		return append(rs, rec)
	})
}

func (a *App) updatePublishRecords(change func([]publishRecord) []publishRecord) error {
	rs, err := a.publishRecords()
	if err != nil {
		return err
	}
	if rs = change(rs); len(rs) == 0 {
		rs = []publishRecord{}
	}
	b, err := json.MarshalIndent(rs, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(a.publishRecordsFile(), append(b, '\n'))
}

package app

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	_ "image/gif" // first frame (16 §4.3 item 6)
	_ "image/jpeg"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/bbcode"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// UserAgent is sent with Workshop and image requests.
const UserAgent = "RimArcho (+https://github.com/ToumanLin/RimArcho)"

// Descriptions (16 §4.3): About.xml from disk, the Steam Workshop description fetched on
// demand for one mod and cached, and the images it embeds.

// SteamAPI is the public, keyless endpoint; tests point App.SteamAPI elsewhere.
const SteamAPI = "https://api.steampowered.com/ISteamRemoteStorage/GetPublishedFileDetails/v1/"

// Description of one mod.
type Description struct {
	About    string // About.xml (the game version's descriptionsByVersion entry if any)
	Workshop string // BBCode from the Workshop page; "" when unknown
	// WorkshopState says why there is no Workshop text, or where it came from:
	// "" (not a workshop mod), "fetched", "cached", "offline" (workshop.fetch off),
	// "not cached" (fetch false), or an error message.
	WorkshopState string
	Updated       time.Time // Workshop time_updated
	// WorkshopLang is the Steam language of Workshop when it is the page's translation into
	// the interface's language (16 §4.3 item 7); "" for the item's default text.
	WorkshopLang string
	// WorkshopLangState says why the translation could not be read (an error message), "" otherwise.
	WorkshopLangState string
	// Show: which to display (16 §4.3 item 2): "workshop", "about", or "both".
	Show string
	// Page: a Git or download-page subscription's page text (BBCode), shown after the others;
	// PageFrom says whose: "loverslab", "page" or "readme" (subscribe.PageText).
	Page     string
	PageFrom string
}

type workshopCache struct {
	Preview     string   `json:"preview,omitempty"`
	AuthorID    string   `json:"author_id,omitempty"`
	Children    []string `json:"children,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	TimeUpdated int64    `json:"time_updated"`
	Manifest    string   `json:"manifest,omitempty"` // hcontent_file: the content's manifest ID
	Fetched     int64    `json:"fetched"`
	Result      int      `json:"result"`
	Subs        int      `json:"subs,omitempty"` // current subscribers (ranks translation packs, 05 §5.8)
}

func (a *App) httpClient() *http.Client {
	if a.HTTP != nil {
		return a.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// WorkshopFetch reports whether RimArcho may go online for descriptions and images.
func (a *App) WorkshopFetch() bool { return a.Store.Meta("cfg:workshop.fetch") != "off" }
func (a *App) WorkshopImages() bool {
	return a.WorkshopFetch() && a.Store.Meta("cfg:workshop.images") != "off"
}

// ModPath is the mod's folder on disk.
func (a *App) ModPath(ix *Index, m *store.Mod) string {
	if s := ix.Source(m.SourceID); s != nil {
		return filepath.Join(s.Root, filepath.FromSlash(m.Rel))
	}
	return m.RealPath
}

// AboutDescription reads <description> (or the game version's descriptionsByVersion
// entry) from the mod's About.xml (or About.xml.disabled), its rich text as BBCode. Read-only.
func (a *App) AboutDescription(ix *Index, m *store.Mod) string {
	dir := filepath.Join(a.ModPath(ix, m), "About")
	var b []byte
	for _, fn := range []string{"About.xml", "About.xml.disabled"} {
		var err error
		if b, err = os.ReadFile(filepath.Join(dir, fn)); err == nil {
			break
		}
	}
	if b == nil {
		return ""
	}
	var x struct {
		Description string `xml:"description"`
		ByVersion   struct {
			Items []struct {
				XMLName xml.Name
				Text    string `xml:",chardata"`
			} `xml:",any"`
		} `xml:"descriptionsByVersion"`
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.Strict = false
	dec.Decode(&x)
	if mm := env.MajorMinor(ix.Env.GameVersion); mm != "" {
		for _, it := range x.ByVersion.Items {
			if strings.EqualFold(it.XMLName.Local, "v"+mm) && strings.TrimSpace(it.Text) != "" {
				return strings.TrimSpace(bbcode.FromRich(it.Text))
			}
		}
	}
	return strings.TrimSpace(bbcode.FromRich(x.Description))
}

func (a *App) cacheDir(sub string) string { return filepath.Join(a.Home, "cache", sub) }

// Describe returns the mod's description. With fetch, a missing or outdated Workshop text
// is fetched (unless workshop.fetch is off); without, only the cache is read.
// A usable old description stays visible during revalidation. An explicit
// refresh still waits for the new answer.
func (a *App) Describe(ix *Index, m *store.Mod, fetch, refresh bool) *Description {
	return a.describe(ix, m, fetch, refresh, true)
}

// DescribeOnce waits for stale text and translations: a one-shot command
// exits before a background fill can commit. Fresh hits still stay local.
func (a *App) DescribeOnce(ix *Index, m *store.Mod, fetch, refresh bool) *Description {
	return a.describe(ix, m, fetch, refresh, false)
}

func (a *App) describe(ix *Index, m *store.Mod, fetch, refresh, background bool) *Description {
	d := &Description{About: a.AboutDescription(ix, m), Show: "about"}
	if subscriptionSource(m) {
		dir := a.ModPath(ix, m)
		if r, err := a.subscriptionRecord(m, dir); err == nil {
			if p := subscribe.DescriptionOf(dir, r); p != nil {
				d.Page, d.PageFrom = p.Shown(), p.From
			}
		}
	}
	id := m.WorkshopID()
	if id == "" || !isDigits(id) {
		d.WorkshopState = ""
		return d
	}
	c, cached := a.readWorkshopCache(id)
	fresh := cached && !refresh
	if fresh {
		age := a.Now().Sub(time.Unix(c.Fetched, 0))
		switch {
		case c.Result != 1:
			fresh = age < 24*time.Hour // removed or private: ask again tomorrow (C01)
		case m.ACFTimeUpdated > 0:
			fresh = c.TimeUpdated >= m.ACFTimeUpdated
		default:
			fresh = age < 7*24*time.Hour
		}
	}
	switch {
	case fresh:
		d.WorkshopState = "cached"
	case !a.WorkshopFetch():
		d.WorkshopState = "offline"
	case !fetch:
		d.WorkshopState = "not cached"
	case background && !refresh && cached && c.Result == 1 && c.Description != "":
		a.readDetails(a.subscriptionContext(), []string{id}, true)
		d.WorkshopState = "cached"
		fetch = false // never block on a translation of the outgoing version
	default:
		ctx := a.subscriptionContext()
		if !refresh && cached && c.Result == 1 && c.Description != "" {
			ctx = workshopRecheck(ctx)
		}
		ans := a.readDetails(ctx, []string{id}, false)[id]
		if ans.err != nil {
			d.WorkshopState = ans.err.Error()
			break
		}
		if cached && (!ans.d.cacheable() || c.supersedes(ans.d)) {
			d.WorkshopState = "cached"
			break
		}
		c, cached = *ans.d, true
		d.WorkshopState = "fetched"
	}
	if cached && c.Result == 1 {
		d.Workshop, d.Updated = c.Description, time.Unix(c.TimeUpdated, 0)
		if d.WorkshopState != "fetched" && d.WorkshopState != "not cached" {
			d.WorkshopState = "cached" // outdated, but better than nothing while offline
		}
		a.localizeWorkshop(d, c, fetch, refresh, background)
	}
	d.Show = choose(d.About, d.Workshop)
	return d
}

// choose implements 16 §4.3 item 2.
func choose(about, ws string) string {
	if strings.TrimSpace(ws) == "" {
		return "about"
	}
	ab, wb := bbcode.Parse(about), bbcode.Parse(ws)
	if bbcode.TextLen(ab) < 300 {
		return "workshop"
	}
	pa, pw := startText(ab), startText(wb)
	n := min(60, len(pa), len(pw))
	if n > 0 && pa[:n] == pw[:n] {
		return "workshop"
	}
	return "both"
}

// startText is the text of a description without its images, spaces collapsed: what
// choose compares (Workshop pages often open with a banner image).
func startText(bs []bbcode.Block) string {
	var keep []bbcode.Block
	for _, b := range bs {
		if b.Kind != bbcode.Image {
			keep = append(keep, b)
		}
	}
	return strings.Join(strings.Fields(bbcode.Plain(keep)), " ")
}

// imageURL is the address to download: imgur page-style links to an image file
// (imgur.com/x.png) go straight to i.imgur.com instead of through a redirect.
func imageURL(u *url.URL) string {
	if (u.Host == "imgur.com" || u.Host == "www.imgur.com") && path.Ext(u.Path) != "" {
		c := *u
		c.Host = "i.imgur.com"
		return c.String()
	}
	return u.String()
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func (a *App) workshopCachePath(id string) string {
	return filepath.Join(a.cacheDir("workshop"), id+".json")
}

func (a *App) readWorkshopCache(id string) (workshopCache, bool) {
	var c workshopCache
	if !isDigits(id) || a.Home == "" {
		return c, false
	}
	b, err := os.ReadFile(a.workshopCachePath(id))
	return c, err == nil && json.Unmarshal(b, &c) == nil && c.ID == id && c.cacheable()
}

func (c *workshopCache) cacheable() bool {
	return c != nil && isDigits(c.ID) && c.Result > 0 && !passingResult(c.Result) && !limitedResult(c.Result)
}

// storeWorkshopCache keeps an answer for the details (16 §4.3); a passing one (busy, rate
// limited) is not kept, so it does not stand in for the description.
func (a *App) storeWorkshopCache(c *workshopCache) {
	if a.Home == "" || !c.cacheable() {
		return
	}
	b, err := json.Marshal(c)
	if err != nil {
		return
	}
	path := a.workshopCachePath(c.ID)
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	a.commitWorkshopCache(func() {
		if cur, ok := a.readWorkshopCache(c.ID); ok && cur.supersedes(c) {
			return
		}
		_ = writeFileAtomic(path, b)
	})
}

// A late response must not roll back a newer revision. Some endpoints
// return only metadata: do not let an incomplete response erase readable
// text or a title at the same revision. Live checks still see the raw reply.
func (c workshopCache) supersedes(next *workshopCache) bool {
	if c.Result == 1 && next.Result == 1 {
		if c.TimeUpdated != next.TimeUpdated {
			return c.TimeUpdated > next.TimeUpdated
		}
		if c.Description != "" && strings.TrimSpace(next.Description) == "" ||
			c.Title != "" && strings.TrimSpace(next.Title) == "" {
			return true
		}
	}
	return c.Fetched > next.Fetched
}

func shortErr(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err.Error()
	}
	return err.Error()
}

// DescImageMaxWidth is the width images are scaled to in the cache (16 §4.3 item 6).
const DescImageMaxWidth = 720

// DescImage returns a description image as a PNG file in the cache, downloading,
// decoding and scaling it on first use. Only http(s) URLs; at most 16 MB downloaded.
func (a *App) DescImage(rawURL string) (path string, w, h int, err error) {
	return a.DescImageContext(netcfg.WithPriority(context.Background(), netcfg.PriorityVisible), rawURL)
}

func validImageURL(u *url.URL) bool {
	return u != nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}

// descImageName is a picture's file in the image cache, by its address.
func descImageName(u *url.URL) string {
	sum := sha1.Sum([]byte(u.String()))
	return hex.EncodeToString(sum[:10]) + ".png"
}

func (a *App) descImageFile(name string) string {
	return filepath.Join(a.cacheDir("workshop-img"), name)
}

// descImagePath is where a picture's cached copy is, or would be.
func (a *App) descImagePath(rawURL string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || !validImageURL(u) {
		return "", false
	}
	return a.descImageFile(descImageName(u)), true
}

// Preview and embedded copies share one download and decode, keyed only by
// the hashed cache path within the same home and HTTP client.
type descImageSize struct{ w, h int }

var descImageReads workshopReads[descImageSize]

// DescImageContext serves a cached picture even when downloads are disabled.
func (a *App) DescImageContext(ctx context.Context, rawURL string) (path string, w, h int, err error) {
	if err := ctx.Err(); err != nil {
		return "", 0, 0, err
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || !validImageURL(u) {
		return "", 0, 0, errors.New("not an http(s) image")
	}
	path = a.descImageFile(descImageName(u))
	if w, h, ok := cachedPNG(path); ok {
		if a.WorkshopImages() {
			netcfg.Work(u.String(), "image", "local", a.operationObserver())(nil)
		}
		return path, w, h, nil
	}
	if !a.WorkshopImages() {
		return "", 0, 0, errors.New("image downloads are off (workshop.images)")
	}
	reader := a.workshopReader() // the fill can outlive the first reader
	size, err := descImageReads.one(ctx, reader, path, false, func(work context.Context) (descImageSize, error) {
		// A previous flight may have finished between the miss and joining.
		if w, h, ok := cachedPNG(path); ok {
			return descImageSize{w, h}, nil
		}
		w, h, err := reader.downloadImage(work, path, u)
		return descImageSize{w, h}, err
	})
	if ctx.Err() != nil {
		return "", 0, 0, ctx.Err()
	}
	if err != nil {
		return "", 0, 0, err
	}
	return path, size.w, size.h, nil
}

func (a *App) downloadImage(ctx context.Context, path string, u *url.URL) (w, h int, err error) {
	// Download whole, then wait for a decode slot: a slow server holds no slot.
	body, invalid, err := a.fetchImage(ctx, u)
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if err != nil {
			invalid()
		}
	}()
	w, h, err = makeCachedPNGContext(ctx, path, DescImageMaxWidth, func() (io.ReadSeeker, func(), error) {
		return bytes.NewReader(body), func() {}, nil
	})
	var bad decodeError
	switch {
	case errors.Is(err, errImageSize):
		return 0, 0, errors.New("image size out of range")
	case errors.As(err, &bad):
		return 0, 0, errors.New("cannot decode the image")
	case err != nil:
		return 0, 0, err
	}
	trimMedia(filepath.Dir(path), ".png", path, 512<<20)
	return w, h, nil
}

// fetchImage downloads a description image's file as it is; invalid notes on the transfer
// that the file turned out to be no picture.
func (a *App) fetchImage(ctx context.Context, u *url.URL) (body []byte, invalid func(), err error) {
	req, err := http.NewRequestWithContext(ctx, "GET", imageURL(u), nil)
	if err != nil {
		return nil, nil, errors.New("invalid image request")
	}
	req.Header.Set("User-Agent", UserAgent)
	client := a.OperationClient("image")
	check := client.CheckRedirect
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if !validImageURL(next.URL) || len(via) >= 10 {
			return errors.New("invalid image redirect")
		}
		// Go otherwise forwards the previous URL, including its query.
		next.Header.Del("Referer")
		if check != nil {
			return check(next, via)
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		// Even nested transport errors can contain signed URLs.
		return nil, nil, errors.New("image download failed")
	}
	defer resp.Body.Close()
	invalid = func() { netcfg.TransferOutcome(resp, "invalid") }
	defer func() {
		if err != nil {
			netcfg.TransferOutcome(resp, "invalid")
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("image download failed: HTTP %d", resp.StatusCode)
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, descImageMaxBytes+1))
	if err != nil {
		return nil, nil, errors.New("image download failed")
	}
	if len(body) > descImageMaxBytes {
		return nil, nil, errors.New("image larger than 16 MB")
	}
	return body, invalid, nil
}

// descImageMaxBytes is the most a description image may download.
const descImageMaxBytes = 16 << 20

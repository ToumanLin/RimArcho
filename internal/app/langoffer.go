package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/langpack"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Translation packs that are not installed (05 §5.8): for a Mod that lacks the target
// language and has no installed pack, the Workshop packs the translation map names, ranked
// by subscribers (keyless GetPublishedFileDetails, Workshop IDs only); for a Mod the map
// does not know, a Workshop title search, run only for that one Mod when its details open.

// PackOffer is a translation pack on the Workshop for a Mod.
type PackOffer struct {
	WorkshopID string `json:"workshop_id"`
	Title      string `json:"title"`
	Subs       int    `json:"subs"` // current subscribers; 0 when not known yet
	From       string `json:"from"` // "map" or "search"
}

// Where offers come from.
const (
	OfferMap    = "map"
	OfferSearch = "search"
)

// offerFresh is how long subscriber counts and search answers are kept.
const offerFresh = 7 * 24 * time.Hour

// offerTarget is the Workshop ID packs of m are looked up by, when m may want one: it has
// Defs or a DLL (a Mod of only language folders is some language's pack), lacks the
// language (for English: always, since only a pack says a Mod is not in English), is not a
// pack itself, and no pack for it is installed.
func (a *App) offerTarget(ix *Index, t *Translations, m *store.Mod) string {
	f := t.Of(m.ID)
	if f == nil || !f.Code || !f.Ordinary() || f.Player != "" || langpack.Ignored(PackageKey(m.PackageID)) {
		return ""
	}
	if f.Own && t.Lang.Key != langpack.English {
		return ""
	}
	if len(t.PacksFor(m.PackageID)) > 0 {
		return ""
	}
	ws := m.WorkshopID()
	if !isDigits(ws) {
		if e, ok := a.WorkshopFor(m.PackageID); ok {
			ws = e.WorkshopID
		}
	}
	if !isDigits(ws) {
		return ""
	}
	return ws
}

// installedWorkshop are the Workshop IDs of the index's live copies.
func installedWorkshop(ix *Index) map[string]bool {
	out := map[string]bool{}
	for _, m := range ix.liveMods() {
		if ws := m.WorkshopID(); ws != "" {
			out[ws] = true
		}
	}
	return out
}

// MapPacks are the map's packs for m that are not installed, in map order, without asking
// Steam (Mod library's lang: and the subscribe op, 16 §2.9).
// pm is a.TranslationMap(), read once by the caller.
func (a *App) MapPacks(ix *Index, t *Translations, m *store.Mod, installed map[string]bool, pm *PackMap) []string {
	if pm == nil {
		return nil
	}
	ws := a.offerTarget(ix, t, m)
	if ws == "" {
		return nil
	}
	var out []string
	for _, id := range pm.Packs(t.Lang.Key, ws) {
		if !installed[id] && id != ws {
			out = append(out, id)
		}
	}
	return out
}

// PackOffers are the Workshop packs for m, best first. With fetch it may go online: the
// subscriber counts not known for a week (one request per 100 packs), and, when the map
// knows no pack, a title search for this Mod (its answer kept a week). Without fetch only
// what is cached counts.
func (a *App) PackOffers(ix *Index, m *store.Mod, fetch bool) ([]PackOffer, error) {
	return a.packOffers(ix, m, fetch, nil)
}

// WindowPackOffers reports expired pack metadata even when the default
// description is fresh. The second, post-rest read returns the new order.
func (a *App) WindowPackOffers(ix *Index, m *store.Mod, fetch bool) ([]PackOffer, bool) {
	var pending bool
	offers, _ := a.packOffers(ix, m, fetch, &pending)
	return offers, !fetch && pending && a.WorkshopFetch()
}

func (a *App) packOffers(ix *Index, m *store.Mod, fetch bool, pending *bool) ([]PackOffer, error) {
	t, err := a.Translations(ix)
	if err != nil {
		return nil, err
	}
	ws := a.offerTarget(ix, t, m)
	if ws == "" {
		return nil, nil
	}
	installed := installedWorkshop(ix)
	pm := a.TranslationMap()
	var offers []PackOffer
	for _, id := range pm.Packs(t.Lang.Key, ws) {
		if !installed[id] && id != ws {
			offers = append(offers, PackOffer{WorkshopID: id, Title: pm.Titles[id], From: OfferMap})
		}
	}
	online := fetch && a.WorkshopFetch()
	// the search: for English only a Mod named in another script (every Mod counts as
	// its own English, so otherwise every Mod opened would search)
	if f := t.Of(m.ID); len(offers) == 0 && (!f.Own || langpack.ForeignScript(m.Name)) {
		offers = a.searchOffers(m, ws, t.Lang.Key, installed, online, pending)
	}
	return a.rankPackOffers(offers, t.Lang.Key, m, online, pending), nil
}

// rankOffers fills in subscriber counts (asking Steam for those not known for a week when
// online), drops items Steam says are gone, and sorts by subscribers.
func (a *App) rankOffers(offers []PackOffer, lang string, m *store.Mod, online bool) []PackOffer {
	return a.rankPackOffers(offers, lang, m, online, nil)
}

func (a *App) rankPackOffers(offers []PackOffer, lang string, m *store.Mod, online bool, pending *bool) []PackOffer {
	if len(offers) == 0 {
		return nil
	}
	ids := make([]string, 0, len(offers))
	for _, o := range offers {
		ids = append(ids, o.WorkshopID)
	}
	// Leave the web API a full request after a busy connector session.
	ctx, cancel := context.WithTimeout(a.subscriptionContext(), workshopConnectorBudget+16*time.Second)
	defer cancel()
	if pending != nil && online {
		ctx = workshopRecheck(ctx)
	}
	known, stale := a.cachedDetails(ctx, ids, online, false, true)
	if pending != nil && stale {
		*pending = true
	}
	var out []PackOffer
	for _, o := range offers {
		c, ok := known[o.WorkshopID]
		if ok && c.Result != 1 {
			continue // removed or private
		}
		if ok {
			o.Subs = c.Subs
			if c.Title != "" {
				o.Title = c.Title
			}
			if o.From == OfferSearch && !langpack.SearchMatch(m.Name, o.Title, slices.ContainsFunc(c.Tags, func(t string) bool { return strings.EqualFold(t, "translation") }), lang) {
				continue // the tags say otherwise, or the title changed
			}
		}
		out = append(out, o)
	}
	slices.SortStableFunc(out, func(x, y PackOffer) int { return y.Subs - x.Subs })
	return out
}

// searchCache is one Mod's title-search answer.
type searchCache struct {
	Fetched int64       `json:"fetched"`
	Found   []PackOffer `json:"found"`
}

func (a *App) searchCachePath(ws, lang string) string {
	return filepath.Join(a.cacheDir("translation-search"), ws+"-"+lang+".json")
}

var searchReads workshopReads[*searchCache]

// searchOffers is the title-search fallback for one Mod: cached a week; online, one search
// page read. Each result passes langpack.SearchMatch.
func (a *App) searchOffers(m *store.Mod, ws, lang string, installed map[string]bool, online bool, pending *bool) []PackOffer {
	path := a.searchCachePath(ws, lang)
	var c searchCache
	b, err := os.ReadFile(path)
	cached := err == nil && json.Unmarshal(b, &c) == nil
	if cached && a.Now().Sub(time.Unix(c.Fetched, 0)) < offerFresh {
		return withoutInstalled(c.Found, installed)
	}
	if pending != nil && cached {
		*pending = true
	}
	if !cached {
		c = searchCache{}
	}
	name := m.Name
	if !online || strings.TrimSpace(name) == "" {
		return withoutInstalled(c.Found, installed)
	}
	parent := a.subscriptionContext()
	if cached {
		parent = workshopRecheck(parent)
	}
	a = a.workshopReader()
	key := a.WorkshopSearch + "/" + ws + "/" + lang
	got, _ := searchReads.one(parent, a, key, pending == nil && len(c.Found) > 0, func(ctx context.Context) (*searchCache, error) {
		items, err := a.workshopSearch(ctx, name+" "+langpack.SearchWord(lang))
		if err != nil || ctx.Err() != nil {
			return nil, err
		}
		next := &searchCache{Fetched: a.Now().Unix()}
		for _, r := range items {
			if r.WorkshopID != ws && langpack.SearchMatch(name, r.Title, false, lang) {
				r.From = OfferSearch
				next.Found = append(next.Found, r)
			}
		}
		// An unrecognized page (login or interstitial) is not evidence
		// that a previously usable search is now empty.
		if len(items) == 0 && len(c.Found) != 0 {
			return &c, nil
		}
		if data, err := json.Marshal(next); err == nil && os.MkdirAll(filepath.Dir(path), 0o755) == nil {
			a.commitWorkshopCache(func() {
				// Compare the snapshot, not second-resolution timestamps.
				cur, err := os.ReadFile(path)
				if (err == nil || os.IsNotExist(err)) && bytes.Equal(cur, b) {
					_ = writeFileAtomic(path, data)
				}
			})
		}
		return next, nil
	})
	if got != nil {
		return withoutInstalled(got.Found, installed)
	}
	return withoutInstalled(c.Found, installed)
}

func withoutInstalled(offers []PackOffer, installed map[string]bool) []PackOffer {
	return slices.DeleteFunc(slices.Clone(offers), func(o PackOffer) bool { return installed[o.WorkshopID] })
}

// WorkshopSearchURL is the Workshop's public search page.
const WorkshopSearchURL = "https://steamcommunity.com/workshop/browse/"

// searchResults is how many of a search page's results are read.
const searchResults = 30

var searchItem = regexp.MustCompile(`<a href="https://steamcommunity\.com/sharedfiles/filedetails/\?id=(\d+)[^"]*"[^>]*>([^<]+)</a>`)

// workshopSearch reads one Workshop search page for RimWorld, anonymously, through the
// Steam request gate (11 §2.1): the items' IDs and titles, in Steam's order.
func (a *App) workshopSearch(ctx context.Context, q string) ([]PackOffer, error) {
	base := a.WorkshopSearch
	if base == "" {
		base = WorkshopSearchURL
	}
	u := base + "?" + url.Values{"appid": {"294100"}, "searchtext": {q}, "browsesort": {"textsearch"}, "section": {"readytouseitems"}}.Encode()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := a.steamDo(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Steam answered %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	return parseWorkshopSearch(string(b)), nil
}

// ParseWorkshopSearch is parseWorkshopSearch for the research measurement (study §6.1).
func ParseWorkshopSearch(page string) []PackOffer { return parseWorkshopSearch(page) }

// parseWorkshopSearch picks the result links whose text is the item's title.
func parseWorkshopSearch(page string) []PackOffer {
	var out []PackOffer
	seen := map[string]bool{}
	for _, m := range searchItem.FindAllStringSubmatch(page, -1) {
		title := strings.TrimSpace(html.UnescapeString(m[2]))
		if title == "" || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		out = append(out, PackOffer{WorkshopID: m[1], Title: title})
		if len(out) == searchResults {
			break
		}
	}
	return out
}

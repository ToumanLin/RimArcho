package feedback

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// SteamCMDResearchPath is where a SteamCMD download record goes: part of Transport research,
// under the same consent (network.research) and into the same aggregate table, counted apart
// from the transport studies (17 §2.2 "SteamCMD downloads", GitHub #75).
const SteamCMDResearchPath = "/transport-research/steamcmd/v1"

// SteamCMDRecord is how one SteamCMD run of Workshop downloads went, in bands only: no item,
// no account name, no address, no time finer than the collector's UTC day, no text from
// SteamCMD's logs but a content-server class and a Valve cache's site code. Its fields are
// the wire schema; the collector checks every one against the same lists (steamcmd-research.mjs).
type SteamCMDRecord struct {
	Version       int    `json:"version"`
	LanguageGroup string `json:"lang_group,omitempty"`
	Login         string `json:"login"`   // anonymous | account
	Attempt       int    `json:"attempt"` // 1 the first run of these items, 2–3 RimArcho's retries
	Items         string `json:"items"`   // SteamCMDItemsBand
	Size          string `json:"size"`    // SteamCMDSizeBand of the bytes the items' logs announced
	End           string `json:"end"`     // SteamCMDEnds
	// The time in each of SteamCMD's steps (SteamCMDPhaseBand)
	Start    string `json:"start"`
	Update   string `json:"update"`
	SignIn   string `json:"sign_in"`
	Prepare  string `json:"prepare"`
	Download string `json:"download"`
	Verify   string `json:"verify"`
	Commit   string `json:"commit"`
	// Bytes written while downloading: none where the system gives no count (macOS)
	FirstByte string `json:"first_byte"` // SteamCMDPhaseBand, "never", "none"
	Gap       string `json:"gap"`        // the longest time without a byte, SteamCMDPhaseBand or "none"
	Rate      string `json:"rate"`       // SteamCMDRateBand
	CDN       string `json:"cdn"`        // SteamCMDCDNs
	Pop       string `json:"pop,omitempty"`
	CDNErrors string `json:"cdn_errors"` // SteamCMDCountBand of content-server failures in content_log.txt
}

var (
	SteamCMDEnds = []string{"ok", "partial", "timeout", "network", "login", "denied", "missing", "disk", "crash", "canceled", "other"}
	SteamCMDCDNs = []string{"valve", "akamai", "china", "cdn", "isp", "lancache", "none"}
	phaseBands   = []string{"none", "lt5s", "lt30s", "lt2m", "lt6m", "gte6m"}
	rateBands    = []string{"none", "zero", "lt16k", "lt128k", "lt1m", "lt8m", "gte8m"}
	sizeBands    = []string{"unknown", "lt1m", "lt16m", "lt128m", "lt1g", "gte1g"}
	itemBands    = []string{"1", "2-5", "6-25"}
	countBands   = []string{"0", "1-2", "3-9", "gte10"}
	popRe        = regexp.MustCompile(`^[a-z]{3}[0-9]{1,2}$`)
)

// SteamCMDPhaseBand bands a step's time. SteamCMD's own wait for an item is about 5 minutes,
// so lt6m holds a run that waited it out once.
func SteamCMDPhaseBand(d time.Duration) string {
	switch {
	case d <= 0:
		return "none"
	case d < 5*time.Second:
		return "lt5s"
	case d < 30*time.Second:
		return "lt30s"
	case d < 2*time.Minute:
		return "lt2m"
	case d < 6*time.Minute:
		return "lt6m"
	}
	return "gte6m"
}

// SteamCMDRateBand bands bytes a second.
func SteamCMDRateBand(perSecond float64) string {
	switch {
	case perSecond <= 0:
		return "zero"
	case perSecond < 16<<10:
		return "lt16k"
	case perSecond < 128<<10:
		return "lt128k"
	case perSecond < 1<<20:
		return "lt1m"
	case perSecond < 8<<20:
		return "lt8m"
	}
	return "gte8m"
}

func SteamCMDSizeBand(n int64) string {
	switch {
	case n <= 0:
		return "unknown"
	case n < 1<<20:
		return "lt1m"
	case n < 16<<20:
		return "lt16m"
	case n < 128<<20:
		return "lt128m"
	case n < 1<<30:
		return "lt1g"
	}
	return "gte1g"
}

func SteamCMDItemsBand(n int) string {
	switch {
	case n <= 1:
		return "1"
	case n <= 5:
		return "2-5"
	}
	return "6-25"
}

func SteamCMDCountBand(n int) string {
	switch {
	case n <= 0:
		return "0"
	case n <= 2:
		return "1-2"
	case n <= 9:
		return "3-9"
	}
	return "gte10"
}

// steamCDNs are the host-name suffixes of Steam's content servers and the CDNs that carry
// them, as public reports name them (research notes 2026-12-12,
// D:\RimArcho-test\day-1213\steamcmd-net\notes.md), with their class: Valve's own servers,
// Akamai, Steam's mainland partners (Steam China, Baishan, Kingsoft, Huawei, Alibaba, Wangsu,
// Perfect World), other CDNs, ISP caches, and a LAN cache. A host outside the list is never
// kept; the collector gets only the class.
var steamCDNs = []struct{ suffix, class string }{
	{".steamcontent.com", "valve"},
	{".steamusercontent.com", "valve"},
	{"lancache.steamcontent.com", "lancache"},
	{".akamaized.net", "akamai"},
	{".akamaihd.net", "akamai"},
	{".steamchina.com", "china"},
	{".eccdnx.com", "china"},
	{".bscstorage.net", "china"},
	{".pinyuncloud.com", "china"},
	{".clngaa.com", "china"},
	{".ksyna.com", "china"},
	{".tnkjmec.com", "china"},
	{".pphimalayanrt.com", "china"},
	{".queniujq.cn", "china"},
	{".8686c.com", "china"},
	{".qtlglb.com", "china"},
	{".wmsjsteam.com", "china"},
	{".wmsj.cn", "china"},
	{".hwcdn.net", "cdn"},
	{".footprint.net", "cdn"},
	{".steam-dns.top.comcast.net", "isp"},
	{"steam.cdn.on.net", "isp"},
	{"steam.cdn.orcon.net.nz", "isp"},
	{"steam.cdn.slingshot.co.nz", "isp"},
	{"steam.cdn.webra.ru", "isp"},
}

var cacheHost = regexp.MustCompile(`^cache\d+-([a-z]{3}[0-9]{1,2})\.steamcontent\.com$`)

// SteamCMDHost classes a host name SteamCMD's content log names: its CDN class, and for one of
// Valve's own caches (cache5-hkg1.steamcontent.com) its site code. ok is false for any host
// that is not a Steam content server, which is never kept.
func SteamCMDHost(host string) (class, pop string, ok bool) {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	best := ""
	for _, c := range steamCDNs {
		// a suffix with a leading dot matches the names under it; one without, that name alone
		match := host == c.suffix
		if strings.HasPrefix(c.suffix, ".") {
			match = strings.HasSuffix(host, c.suffix)
		}
		if match && len(c.suffix) > len(best) {
			best, class = c.suffix, c.class
		}
	}
	if best == "" {
		return "", "", false
	}
	if m := cacheHost.FindStringSubmatch(host); m != nil {
		pop = m[1]
	}
	return class, pop, true
}

// Valid says whether r keeps to the wire schema, as the collector checks it.
func (r SteamCMDRecord) Valid() bool {
	in := func(list []string, s string) bool { return slices.Contains(list, s) }
	phases := []string{r.Start, r.Update, r.SignIn, r.Prepare, r.Download, r.Verify, r.Commit, r.Gap}
	for _, p := range phases {
		if !in(phaseBands, p) {
			return false
		}
	}
	return r.Version == 1 && in([]string{"", "zh-Hans", "other"}, r.LanguageGroup) &&
		in([]string{"anonymous", "account"}, r.Login) && r.Attempt >= 1 && r.Attempt <= 3 &&
		in(itemBands, r.Items) && in(sizeBands, r.Size) && in(SteamCMDEnds, r.End) &&
		(in(phaseBands, r.FirstByte) || r.FirstByte == "never") && in(rateBands, r.Rate) &&
		in(SteamCMDCDNs, r.CDN) && (r.Pop == "" || r.CDN == "valve" && popRe.MatchString(r.Pop)) &&
		in(countBands, r.CDNErrors)
}

// UploadSteamCMDRecord sends one record to the aggregate collector, once: nothing is queued
// or written to disk, as with the transport studies.
func UploadSteamCMDRecord(ctx context.Context, r SteamCMDRecord) error {
	if !r.Valid() {
		return errors.New("invalid SteamCMD record")
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	q, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(q, http.MethodPost, researchOrigin+SteamCMDResearchPath, bytes.NewReader(b))
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", researchAgent)
	t := netcfg.FeedbackTCP(nil, "")
	defer t.CloseIdleConnections()
	res, err := strictClient(t).Do(req)
	if err != nil {
		return errors.New("SteamCMD record could not reach the collector")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("SteamCMD record: collector returned HTTP %d", res.StatusCode)
	}
	return nil
}

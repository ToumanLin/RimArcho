package steamboot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// App and both package IDs are fixed. This is not a general Mod downloader.
const App = 294100
const RSC = 3864250545
const Client = 3864250492
const BetaClient = 3864369965
const BetaRSC = 3864369932

type source struct {
	hosts     []string
	local     []string
	permit    string
	httpOnly  uint8     // Groups offered without any HTTPS-capable node.
	failed    *sync.Map // per package only; never shared with another download
	key       []byte
	gid, code uint64
}

const fallbackCM = "cmp1-sea1.steamserver.net:443"

func directory(ctx context.Context) []string {
	hosts, _ := directoryWith(ctx, http.DefaultClient)
	return append(hosts, fallbackCM)
}
func directoryWith(ctx context.Context, client *http.Client) ([]string, bool) {
	var ok bool
	ctx, end := context.WithTimeout(ctx, 4*time.Second)
	defer end()
	var hosts []string
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.steampowered.com/ISteamDirectory/GetCMListForConnect/v1/?cellid=0&cmtype=websockets", nil)
	if r, e := client.Do(req); e == nil {
		defer r.Body.Close()
		ok = r.StatusCode == http.StatusOK
		var d struct {
			Response struct{ ServerList []struct{ Endpoint string } }
		}
		if json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&d) == nil {
			for _, h := range d.Response.ServerList {
				if strings.HasSuffix(h.Endpoint, ".steamserver.net:443") && !strings.ContainsAny(h.Endpoint, "/@?#") {
					hosts = append(hosts, h.Endpoint)
					if len(hosts) == 2 {
						break
					}
				}
			}
		}
	}
	return hosts, ok && len(hosts) > 0
}
func resolve(ctx context.Context, id uint64) (source, error) {
	var out source
	if id != Client && id != RSC && id != BetaClient && id != BetaRSC {
		return out, errInvalid
	}
	var s *cm
	var e error
	login := stage(ctx, "login")
	for _, h := range directory(ctx) {
		s, e = connect(ctx, h)
		if e == nil {
			break
		}
	}
	login(e == nil)
	if e != nil {
		return out, fmt.Errorf("login: %w", e)
	}
	defer s.c.CloseNow()
	meta := stage(ctx, "metadata")
	valid := false
	defer func() { meta(valid) }()
	b, e := s.call(ctx, 151, "PublishedFile.GetDetails", msg(nil).fixed(1, id))
	if e != nil {
		return out, fmt.Errorf("details: %w", e)
	}
	d := b.get(1)
	out.gid = d.u(14)
	if d.u(1) != 1 || d.u(2) != id || d.u(5) != App || d.u(21) != 3 || d.u(28) != 0 || out.gid == 0 {
		return out, fmt.Errorf("item result %d visibility %d", d.u(1), d.u(21))
	}
	b, e = s.call(ctx, 5438, "", msg(nil).num(1, App).num(2, App))
	if e != nil {
		return out, fmt.Errorf("key: %w", e)
	}
	if b.u(1) != 1 || b.u(2) != App || len(b.get(3)) != 32 {
		return out, fmt.Errorf("depot result %d", b.u(1))
	}
	out.key = b.get(3)
	out, e = servers(ctx, s, out)
	if e == nil && out.httpOnly&1 != 0 && len(out.local) > 0 && (id == BetaClient || id == BetaRSC) {
		out.permit = anonymousPermit(ctx, s, out.local[0])
	}
	// Download fallbacks are not assignments from the server directory.
	if e == nil && len(out.hosts) < 4 {
		out.hosts = append(out.hosts, "cache9-lax2.steamcontent.com", "cache1-lax2.steamcontent.com")
	}
	valid = e == nil
	return out, e
}

func servers(ctx context.Context, s *cm, out source) (source, error) {
	b, e := s.call(ctx, 151, "ContentServerDirectory.GetManifestRequestCode", msg(nil).num(1, App).num(2, App).num(3, out.gid))
	if e != nil {
		return out, fmt.Errorf("manifest code: %w", e)
	}
	out.code = b.u(1)
	b, e = s.call(ctx, 151, "ContentServerDirectory.GetServersForSteamPipe", msg(nil).num(1, 0).num(2, 32))
	if e != nil {
		return out, fmt.Errorf("cdn: %w", e)
	}
	return assigned(out, b.fields(1))
}

// Only download resolution may supplement the directory with fixed HTTPS
// mirrors. Keep explicit HTTP-only assignments distinct from missing groups.
func assigned(out source, entries []msg) (source, error) {
	var offered, usable uint8
	for _, v := range entries {
		h := string(v.get(8))
		local := localCDN(h)
		if (local || strings.HasSuffix(h, ".steamcontent.com")) && !strings.ContainsAny(h, "/:@?#") && v.u(10) == 0 {
			group := uint8(2)
			if local {
				group = 1
			}
			offered |= group
			if string(v.get(12)) == "unavailable" {
				if local && string(v.get(9)) == h && string(v.get(1)) == "CDN" && v.u(7) == 0 && len(v.fields(13)) == 0 {
					out.local = append(out.local, h)
				}
				continue
			}
			usable |= group
			out.hosts = append(out.hosts, h)
		}
	}
	out.httpOnly = offered &^ usable
	if offered == 0 {
		return out, fmt.Errorf("no CDN (%d servers)", len(entries))
	}
	out.failed = &sync.Map{}
	return out, nil
}

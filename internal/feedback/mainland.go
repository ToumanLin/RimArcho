package feedback

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// The mainland ingress (17 §2.2 "Mainland ingress", feedback-relay/ingress) forwards
// feedback with its receipt, Mod facts and suspicious-Mod reports to the relay. RimArcho
// tries it once, unless network.fallback is off (netcfg.MainlandIngress), only once
// MainlandHost exists, and only after the relay itself could not be reached: a
// relay that answered, even with an error, is final. It is not a netcfg route: those keep
// the host and change how it is reached, while the ingress is another host that takes only
// these paths.

// mainlandClient is the ingress's client; tests replace it.
var mainlandClient = func() *http.Client { return strictClient(netcfg.FeedbackTCP(nil, "")) }

// officialRelays are the hosts whose uploads the ingress forwards for; a request to any other
// relay (a test's, a self-hosted one) never moves to the ingress. Tests add theirs.
var officialRelays = []string{primaryFeedbackHost, legacyFeedbackHost}

// mainlandURL is the ingress's address for path when an upload to endpoint may use it, or nil.
func mainlandURL(endpoint *url.URL, path string) *url.URL {
	if MainlandHost == "" || !netcfg.MainlandIngress() || endpoint == nil || !slices.Contains(officialRelays, endpoint.Host) {
		return nil
	}
	return &url.URL{Scheme: "https", Host: MainlandHost, Path: path}
}

// viaMainland sends the same delivery (same body, same Idempotency-Key, so the relay's
// receipt makes it one report whichever way arrives) to the ingress when the relay could
// not be reached by any route; otherwise the relay's own result stands.
func (r deliveryRequest) viaMainland(ctx context.Context, res deliveryResponse, err error) (deliveryResponse, error) {
	u := mainlandURL(r.endpoint, "/report/v2")
	if err == nil || u == nil || ctx.Err() != nil || !reachabilityError(err) {
		return res, err
	}
	m := r
	m.endpoint = u
	if alt, altErr := m.roundTrip(ctx, mainlandClient().Do, 8*time.Second); altErr == nil {
		return alt, nil
	}
	return res, err
}

// mainlandRetry gives the ingress's address for a facts or suspicious-Mod upload whose
// request to the relay failed with err, or "" when it should not be tried.
func mainlandRetry(ctx context.Context, endpoint, path string, err error) string {
	e, _ := url.Parse(endpoint)
	u := mainlandURL(e, path)
	if u == nil || ctx.Err() != nil || !reachabilityError(err) {
		return ""
	}
	return u.String()
}

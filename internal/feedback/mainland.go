package feedback

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// The mainland ingress (17 §2.2 "Mainland ingress", feedback-relay/ingress) forwards
// feedback with its receipt, Mod facts and suspicious-Mod reports to the relay. RimArcho
// tries it once, only when the player allows it (netcfg.MainlandIngress, off by default),
// only once MainlandHost exists, and only after the relay itself could not be reached: a
// relay that answered, even with an error, is final. It is not a netcfg route: those keep
// the host and change how it is reached, while the ingress is another host that takes only
// these paths.

// mainlandClient is the ingress's client; tests replace it.
var mainlandClient = func() *http.Client { return strictClient(netcfg.FeedbackTCP(nil, "")) }

// mainlandURL is the ingress's address for path, or nil when it may not be used.
func mainlandURL(path string) *url.URL {
	if MainlandHost == "" || !netcfg.MainlandIngress() {
		return nil
	}
	return &url.URL{Scheme: "https", Host: MainlandHost, Path: path}
}

// viaMainland sends the same delivery (same body, same Idempotency-Key, so the relay's
// receipt makes it one report whichever way arrives) to the ingress when the relay could
// not be reached by any route; otherwise the relay's own result stands.
func (r deliveryRequest) viaMainland(ctx context.Context, res deliveryResponse, err error) (deliveryResponse, error) {
	u := mainlandURL("/report/v2")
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
func mainlandRetry(ctx context.Context, path string, err error) string {
	u := mainlandURL(path)
	if u == nil || ctx.Err() != nil || !reachabilityError(err) {
		return ""
	}
	return u.String()
}

package feedback

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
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

// mainlandAddr turns veiled, the IPv4 address XORed with mainlandKey, back into the
// address. The XOR is its own inverse: veiling a new address is the same operation
// (TestMainlandAddrVeiled prints it). An unreadable value gives "", which turns the
// ingress off.
func mainlandAddr(veiled string) string {
	b, err := hex.DecodeString(veiled)
	if err != nil || len(b) != net.IPv4len {
		return ""
	}
	k := mainlandKey()
	for i := range b {
		b[i] ^= k[i]
	}
	return net.IP(b).String()
}

// mainlandKey ties the veil to the pin, so the address and the key it must present change
// together.
func mainlandKey() [sha256.Size]byte {
	return sha256.Sum256([]byte("rimarcho mainland ingress\n" + MainlandPin))
}

// mainlandClient is the ingress's client: the pinned TLS of mainlandTLS, through the
// configured proxy like any upload. Tests replace it.
var mainlandClient = func() *http.Client {
	t := netcfg.FeedbackTCP(mainlandTLS(MainlandPin), "")
	t.Proxy = netcfg.ProxyFor
	return strictClient(t)
}

// mainlandTLS connects to the ingress by address, so no server name (SNI) is sent, and
// accepts only a certificate whose public key hashes to pin: the check a CA would do,
// without a CA or a name to block.
func mainlandTLS(pin string) *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 || keyPin(cs.PeerCertificates[0]) != pin {
				return errors.New("mainland ingress: certificate key does not match its pin")
			}
			return nil
		}}
}

// keyPin is the base64 SHA-256 of a certificate's public key.
func keyPin(c *x509.Certificate) string {
	sum := sha256.Sum256(c.RawSubjectPublicKeyInfo)
	return base64.StdEncoding.EncodeToString(sum[:])
}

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

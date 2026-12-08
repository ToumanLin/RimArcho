package feedback

import (
	"context"
	"crypto/tls"
	"errors"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// 17 §2.2 "Official feedback": ordinary TCP delivery (netcfg.FeedbackTCP) follows the
// configured proxy, a plain transport with no mirror chain or local-proxy probing; the
// QUIC / ECH alternate is used only when no proxy is configured for the relay.
func TestRule17FeedbackTransportFollowsProxy(t *testing.T) {
	if tr := netcfg.FeedbackTCP(nil, ""); tr.Proxy == nil {
		t.Error("FeedbackTCP ignores the configured proxy")
	}
	if tr := netcfg.FeedbackTCP(&tls.Config{}, "192.0.2.1"); tr.Proxy != nil {
		t.Error("the direct ECH transport goes through a proxy")
	}
	netcfg.Configure(netcfg.Settings{Proxy: "http://127.0.0.1:1"})
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	u, _ := officialDelivery("https://feedback.zixianz.com/report")
	r := deliveryRequest{endpoint: u, snapshot: deliverySnapshot{id: "fixture", body: []byte("{}")}}
	if _, err := r.alternate(context.Background()); !errors.Is(err, errProxyDelivery) {
		t.Errorf("with a proxy configured the QUIC/ECH alternate ran: %v", err)
	}
}

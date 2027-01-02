package cmds_test

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule17DataUntrustedCertificate: 17 §2.2: when a program on this computer answers for
// GitHub with a certificate the system does not trust, a failed update of the community data
// says so, and not that GitHub could not be reached, with fallback network off or on.
func TestRule17DataUntrustedCertificate(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	defer srv.Close()
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	for _, fallback := range []string{"off", netcfg.FallbackOn} {
		e := testkit.New(t)
		base := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if !strings.HasPrefix(addr, "raw.githubusercontent.com:") {
				return nil, &net.OpError{Op: "dial", Net: network, Err: io.EOF} // the mirrors
			}
			return new(net.Dialer).DialContext(ctx, network, srv.Listener.Addr().String())
		}}
		e.App.HTTP = &http.Client{Transport: netcfg.New(base)}
		netcfg.Configure(netcfg.Settings{Proxy: "off", Fallback: fallback})
		out, _ := e.Run("data", "update")
		if !strings.Contains(out, "does not trust the certificate") || strings.Contains(out, "Turn on fallback network") {
			t.Errorf("fallback %s: %s", fallback, out)
		}
	}
}

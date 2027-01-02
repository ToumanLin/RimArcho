package cmds_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule17DataUntrustedCertificate: 17 §2.2: when a program on this computer answers for
// GitHub with a certificate the system does not trust, a failed update of the community data
// says so, and not that GitHub could not be reached, with fallback network off or on.
func TestRule17DataUntrustedCertificate(t *testing.T) {
	// for GitHub's name, as such a program makes it: another name is another error on Linux
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"raw.githubusercontent.com"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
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

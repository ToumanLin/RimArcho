package cmds_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule17DataFallbackOff: 17 §2.2: with GitHub unreachable and fallback network off, a
// failed update of the community data says to turn fallback network on.
func TestRule17DataFallbackOff(t *testing.T) {
	e := testkit.New(t)
	base := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("dial tcp 0.0.0.0:443: connection refused")
	}}
	e.App.HTTP = &http.Client{Transport: netcfg.New(base)}
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	netcfg.Configure(netcfg.Settings{Proxy: "off", Fallback: "off"})
	out, _ := e.Run("data", "update")
	if !strings.Contains(out, "Turn on fallback network") || strings.Count(out, "failed: ") != 1 {
		t.Errorf("data update: %s", out)
	}
}

package netcfg

import (
	"context"
	"github.com/coder/websocket"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestRule17SteamSocket: an HTTP upgrade must stay bidirectional through
// both the route and the scheduler so Steam bootstrap can log in (17 §2.2).
func TestRule17SteamSocket(t *testing.T) {
	setup(t)
	Configure(Settings{Proxy: "off"})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		kind, b, err := c.Read(ctx)
		if err == nil {
			_ = c.Write(ctx, kind, b)
		}
	}))
	defer s.Close()
	client := routed(t, map[string]string{"cm.example.org": s.Listener.Addr().String()})
	c, _, err := websocket.Dial(ctx, "ws://cm.example.org/cmsocket/", &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if err = c.Write(ctx, websocket.MessageBinary, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	_, got, err := c.Read(ctx)
	if err != nil || string(got) != "hello" {
		t.Fatal(err)
	}
}

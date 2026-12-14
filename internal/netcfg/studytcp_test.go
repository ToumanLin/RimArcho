package netcfg

import (
	"bytes"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// recordingListener keeps the first bytes each accepted connection reads.
type recordingListener struct {
	net.Listener
	mu    sync.Mutex
	first []byte
}

type recordingConn struct {
	net.Conn
	l *recordingListener
}

func (c recordingConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.l.mu.Lock()
	if len(c.l.first) < 4096 {
		c.l.first = append(c.l.first, b[:n]...)
	}
	c.l.mu.Unlock()
	return n, err
}

func (l *recordingListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return recordingConn{c, l}, nil
}

// TestStudyTCPSplitsClientHello: the split leg sends the ClientHello as two TLS handshake
// records cut inside the server name, and an ordinary TLS server still completes it; the
// port leg dials the peer on the URL's port.
func TestStudyTCPSplitsClientHello(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") }))
	rec := &recordingListener{Listener: srv.Listener}
	srv.Listener = rec
	srv.StartTLS()
	defer srv.Close()
	host, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	cfg := &tls.Config{ServerName: "example.com", RootCAs: srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs}
	tr := StudyTCP(cfg, host, port, "example.com")
	defer tr.CloseIdleConnections()
	res, err := (&http.Client{Transport: tr}).Get("https://example.com:" + port + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(b) != "ok" {
		t.Fatal(string(b))
	}
	rec.mu.Lock()
	first := rec.first
	rec.mu.Unlock()
	if len(first) < 10 || first[0] != 0x16 {
		t.Fatalf("first record % x", first[:min(len(first), 10)])
	}
	n1 := int(first[3])<<8 | int(first[4])
	second := first[5+n1:]
	if len(second) < 5 || second[0] != 0x16 {
		t.Fatal("the ClientHello came as one record")
	}
	name := []byte("example.com")
	whole := append(append([]byte{}, first[5:5+n1]...), second[5:]...)
	at := bytes.Index(whole, name)
	if at < 0 || !(at < n1 && n1 < at+len(name)) {
		t.Fatalf("cut at %d, name at %d", n1, at)
	}
}


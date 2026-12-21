package netcfg

import (
	"bytes"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

// wireListener keeps what the server's first connection reads, read by read, and when.
type wireListener struct {
	net.Listener
	mu    sync.Mutex
	reads [][]byte
	at    []time.Time
}

type wireConn struct {
	net.Conn
	l *wireListener
}

// Read offers a buffer larger than any ClientHello, so one read is what one write delivered,
// then hands crypto/tls the bytes it asked for.
func (l *wireListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &wireBuffer{wireConn: wireConn{c, l}}, nil
}

type wireBuffer struct {
	wireConn
	rest []byte
}

func (c *wireBuffer) Read(b []byte) (int, error) {
	if len(c.rest) == 0 {
		buf := make([]byte, 64<<10)
		n, err := c.Conn.Read(buf)
		if err != nil {
			return 0, err
		}
		c.rest = buf[:n]
		c.l.mu.Lock()
		c.l.reads, c.l.at = append(c.l.reads, slices.Clone(c.rest)), append(c.l.at, time.Now())
		c.l.mu.Unlock()
	}
	n := copy(b, c.rest)
	c.rest = c.rest[n:]
	return n, nil
}

// writeLog records each write a connection is given.
type writeLog struct {
	net.Conn
	writes [][]byte
}

func (w *writeLog) Write(b []byte) (int, error) {
	w.writes = append(w.writes, slices.Clone(b))
	return len(b), nil
}

// handshakeRecords splits b into its whole leading TLS handshake records' bodies.
func handshakeRecords(b []byte) (bodies [][]byte) {
	for len(b) >= 5 && b[0] == 0x16 {
		n := int(b[3])<<8 | int(b[4])
		if len(b) < 5+n {
			break
		}
		bodies, b = append(bodies, b[5:5+n]), b[5+n:]
	}
	return bodies
}

// TestRule17StudyTCPHelloCuts: what each Transport Research TCP leg puts on the wire (17 §2.2):
// plain, one record in one write; tcp-split, two records in two writes; record1, two records
// in one write; seg, one record in two writes about 20 ms apart. Every cut falls at the same
// byte, inside the server name; joined again, the handshake message is the uncut one; and an
// ordinary TLS server completes each.
func TestRule17StudyTCPHelloCuts(t *testing.T) {
	const name = "example.com"
	// The writes themselves, from one fixed hello.
	hello := append([]byte{1, 0, 0, 60}, bytes.Repeat([]byte{7}, 60)...)
	copy(hello[20:], name)
	record := append([]byte{0x16, 3, 1, 0, byte(len(hello))}, hello...)
	at := 20 + len(name)/2
	for _, c := range []struct {
		cut     HelloCut
		writes  []int // each write's length
		records []int // each record's body length, over the whole stream
	}{
		{CutRecordsWrites, []int{5 + at, 5 + len(hello) - at}, []int{at, len(hello) - at}},
		{CutRecords, []int{10 + len(hello)}, []int{at, len(hello) - at}},
		{CutWrites, []int{5 + at, len(hello) - at}, []int{len(hello)}},
	} {
		w := &writeLog{}
		cc := &cutHello{Conn: w, name: name, cut: c.cut}
		if n, err := cc.Write(record); n != len(record) || err != nil {
			t.Fatal(n, err)
		}
		var writes, records []int
		for _, b := range w.writes {
			writes = append(writes, len(b))
		}
		bodies := handshakeRecords(bytes.Join(w.writes, nil))
		for _, b := range bodies {
			records = append(records, len(b))
		}
		if !slices.Equal(writes, c.writes) || !slices.Equal(records, c.records) || !bytes.Equal(bytes.Join(bodies, nil), hello) {
			t.Errorf("cut %d: writes %v, records %v; want %v, %v", c.cut, writes, records, c.writes, c.records)
		}
		cc.Write([]byte("later"))
		if string(w.writes[len(w.writes)-1]) != "later" {
			t.Errorf("cut %d touched a write after the ClientHello", c.cut)
		}
	}

	// The same from crypto/tls to a real server on loopback, as the server reads it.
	for _, c := range []struct {
		cut              HelloCut
		records, arrives int
	}{{CutNone, 1, 1}, {CutRecordsWrites, 2, 0}, {CutRecords, 2, 1}, {CutWrites, 1, 2}} {
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") }))
		wire := &wireListener{Listener: srv.Listener}
		srv.Listener = wire
		srv.StartTLS()
		host, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
		cfg := &tls.Config{ServerName: name, RootCAs: srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs}
		tr := StudyTCP(cfg, host, port, name, c.cut)
		res, err := (&http.Client{Transport: tr}).Get("https://" + name + ":" + port + "/")
		if err != nil {
			t.Fatalf("cut %d: %v", c.cut, err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		tr.CloseIdleConnections()
		srv.Close()
		wire.mu.Lock()
		// The ClientHello ends with the read that completes its handshake message.
		var stream []byte
		arrivals := 0
		for _, r := range wire.reads {
			stream = append(stream, r...)
			arrivals++
			if m := bytes.Join(handshakeRecords(stream), nil); len(m) >= 4 && len(m) >= 4+int(m[1])<<16+int(m[2])<<8+int(m[3]) {
				break
			}
		}
		bodies := handshakeRecords(stream)
		gap := time.Duration(0)
		if arrivals > 1 {
			gap = wire.at[1].Sub(wire.at[0])
		}
		wire.mu.Unlock()
		// Two back-to-back writes may arrive as one read, so tcp-split's arrivals are not
		// checked here: its writes are, above.
		if string(b) != "ok" || len(bodies) != c.records || c.arrives != 0 && arrivals != c.arrives {
			t.Fatalf("cut %d: body %q, %d records in %d arrivals; want %d in %d", c.cut, b, len(bodies), arrivals, c.records, c.arrives)
		}
		if c.cut == CutWrites && gap < helloCutGap/2 {
			t.Errorf("the two writes arrived %v apart", gap)
		}
		if i := bytes.Index(bytes.Join(bodies, nil), []byte(name)); i < 0 || c.records == 2 && len(bodies[0]) != i+len(name)/2 ||
			c.cut == CutWrites && len(wire.reads[0]) != 5+i+len(name)/2 {
			t.Errorf("cut %d: the cut is not inside the server name (at %d)", c.cut, i)
		}
	}
}

// Package steamboot retrieves only RimArcho release artifacts, never subscriptions.
package steamboot

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/coder/websocket"
	p "google.golang.org/protobuf/encoding/protowire"
	"io"
	"net/http"
	"time"
)

// Field numbers follow Valve's Steam protobuf messages. Only decode
// the small set used by anonymous logon and content delivery.
type msg []byte

func (m msg) num(i p.Number, v uint64) msg { return p.AppendVarint(p.AppendTag(m, i, p.VarintType), v) }
func (m msg) fixed(i p.Number, v uint64) msg {
	return p.AppendFixed64(p.AppendTag(m, i, p.Fixed64Type), v)
}
func (m msg) str(i p.Number, v string) msg { return p.AppendString(p.AppendTag(m, i, p.BytesType), v) }
func (m msg) fields(i p.Number) []msg {
	var out []msg
	for len(m) > 0 {
		n, t, l := p.ConsumeTag(m)
		if l < 0 {
			return nil
		}
		m = m[l:]
		k := p.ConsumeFieldValue(n, t, m)
		if k < 0 {
			return nil
		}
		if n == i {
			var v uint64
			switch t {
			case p.BytesType:
				b, _ := p.ConsumeBytes(m)
				out = append(out, b)
			case p.Fixed64Type:
				v, _ = p.ConsumeFixed64(m)
			case p.VarintType:
				v, _ = p.ConsumeVarint(m)
			default:
				return nil
			}
			if t != p.BytesType {
				return []msg{binary.LittleEndian.AppendUint64(nil, v)}
			}
		}
		m = m[k:]
	}
	return out
}
func (m msg) get(i p.Number) msg {
	a := m.fields(i)
	if len(a) > 0 {
		return a[0]
	}
	return nil
}
func (m msg) u(i p.Number) uint64 {
	b := m.get(i)
	if len(b) != 8 {
		return 0
	}
	return binary.LittleEndian.Uint64(b)
}

var le = binary.LittleEndian
var errInvalid = errors.New("invalid Steam package response")

type studyLimitKey struct{}
type steamResult struct {
	op   string
	code uint64
}

func (r steamResult) Error() string { return fmt.Sprintf("Steam %s result %d", r.op, r.code) }

type cm struct {
	c                  *websocket.Conn
	user, session, job uint64
}

func (s *cm) call(ctx context.Context, kind uint32, method string, b msg) (msg, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	s.job++
	h := msg(nil).fixed(1, s.user).num(2, s.session).fixed(10, s.job)
	if method != "" {
		h = h.str(12, method+"#1")
	}
	frame := le.AppendUint32(nil, kind|1<<31)
	frame = le.AppendUint32(frame, uint32(len(h)))
	if err := s.c.Write(ctx, websocket.MessageBinary, append(append(frame, h...), b...)); err != nil {
		return nil, err
	}
	for {
		_, data, err := s.c.Read(ctx)
		if err != nil {
			return nil, err
		}
		res, ok, err := s.parse(data, kind, false)
		if r, ok := err.(steamResult); ok && (r.code == 84 || r.code == 25) {
			if stop, _ := ctx.Value(studyLimitKey{}).(func()); stop != nil {
				stop()
			}
		}
		if err != nil || ok {
			return res, err
		}
	}
}
func (s *cm) parse(data []byte, kind uint32, nested bool) (msg, bool, error) {
	if len(data) < 8 {
		return nil, false, errInvalid
	}
	code := le.Uint32(data) & 0x7fffffff
	if code != 1 && code != 751 && code != 147 && code != 5439 {
		return nil, false, nil
	}
	n := int(le.Uint32(data[4:]))
	if n < 0 || n > len(data)-8 {
		return nil, false, errInvalid
	}
	h, b := msg(data[8:8+n]), msg(data[8+n:])
	if code == 1 && !nested {
		multi := b.get(2)
		if b.u(1) > 0 {
			g, e := gzip.NewReader(bytes.NewReader(multi))
			if e != nil {
				return nil, false, e
			}
			defer g.Close()
			multi, e = io.ReadAll(io.LimitReader(g, 8<<20))
			if e != nil {
				return nil, false, e
			}
		}
		for len(multi) >= 4 {
			l := int(le.Uint32(multi))
			multi = multi[4:]
			if l < 0 || l > len(multi) {
				return nil, false, errInvalid
			}
			if v, ok, e := s.parse(multi[:l], kind, true); ok || e != nil {
				return v, ok, e
			}
			multi = multi[l:]
		}
	}
	if kind == 5514 && code == 751 {
		if b.u(1) != 1 {
			return nil, false, steamResult{"login", b.u(1)}
		}
		s.user = h.u(1)
		s.session = h.u(2)
		return b, true, nil
	}
	if h.u(11) == s.job && (code == 147 || code == 5439) {
		if code == 147 && h.u(13) != 1 {
			return nil, false, steamResult{"service", h.u(13)}
		}
		return b, true, nil
	}
	return nil, false, nil
}
func connect(ctx context.Context, host string) (*cm, error) {
	return connectWith(ctx, host, nil, nil)
}
func connectWith(ctx context.Context, host string, client *http.Client, record func(string, time.Duration, bool)) (*cm, error) {
	ctx, stop := context.WithTimeout(ctx, 9*time.Second)
	defer stop()
	start := time.Now()
	c, _, err := websocket.Dial(ctx, "wss://"+host+"/cmsocket/", &websocket.DialOptions{HTTPClient: client})
	if record != nil {
		record("connect", time.Since(start), err == nil)
	}
	if err != nil {
		return nil, err
	}
	c.SetReadLimit(8 << 20)
	s := &cm{c: c, user: 1<<56 | 10<<52}
	if err := ctx.Err(); err != nil {
		c.CloseNow()
		return nil, err
	}
	start = time.Now()
	_, err = s.call(ctx, 5514, "", msg(nil).num(1, 65581).str(6, "english").num(7, 20))
	if record != nil {
		record("login", time.Since(start), err == nil)
	}
	if err != nil {
		c.CloseNow()
		return nil, err
	}
	return s, nil
}

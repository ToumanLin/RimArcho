package netcfg

import (
	"hash/maphash"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"
)

// No polling worker, disk state or telemetry. Only compare a process-local
// fingerprint of the active non-loopback address set, not Wi-Fi names.
var networkState networkSnapshot

type networkSnapshot struct {
	sync.Mutex
	next        time.Time
	known       bool
	fingerprint uint64
}

var networkSeed = maphash.MakeSeed()

func interfaceMark() (uint64, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return 0, err
	}
	var keys []string
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.IsGlobalUnicast() {
			keys = append(keys, n.String())
		}
	}
	slices.Sort(keys)
	var h maphash.Hash
	h.SetSeed(networkSeed)
	for _, k := range keys {
		h.WriteString(k)
		h.WriteByte(0)
	}
	return h.Sum64(), nil
}
func refreshNetwork() {
	networkState.refresh(time.Now(), interfaceMark)
}

func (s *networkSnapshot) refresh(now time.Time, sample func() (uint64, error)) {
	s.Lock()
	defer s.Unlock()
	if now.Before(s.next) {
		return
	}
	s.next = now.Add(15 * time.Second)
	mark, err := sample()
	if err != nil {
		return
	}
	if s.known && mark != s.fingerprint {
		networkChanged()
	}
	s.known = true
	s.fingerprint = mark
}

// Generation isolates coalesced cache fills without revealing route settings.
type Generation struct{ current *Settings }

func NetworkGeneration() Generation {
	refreshNetwork()
	return Generation{cur.Load()}
}

func networkChanged() {
	sysCache.Lock()
	sysCache.at = time.Time{}
	sysCache.Unlock()
	mem.Lock()
	s := current()
	resetLocked(&s)
	mem.Unlock()
}

// NetworkPool holds no cookies or authentication. A new generation starts
// with fresh sockets even if the old pool still has active HTTP/2 streams.
type NetworkPool struct {
	mu               sync.Mutex
	template, active *http.Transport
	generation       *Settings
}

func NewPool(template *http.Transport) *NetworkPool {
	return &NetworkPool{template: template}
}
func (p *NetworkPool) transport() *http.Transport {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := cur.Load()
	if p.active == nil || p.generation != s {
		if p.active != nil {
			p.active.CloseIdleConnections()
		}
		p.active = p.template.Clone()
		p.generation = s
	}
	return p.active
}
func (p *NetworkPool) RoundTrip(r *http.Request) (*http.Response, error) {
	refreshNetwork()
	return p.transport().RoundTrip(r)
}
func (p *NetworkPool) CloseIdleConnections() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active != nil {
		p.active.CloseIdleConnections()
	}
}

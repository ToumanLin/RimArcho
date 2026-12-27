package releasefeed

import (
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestRule17SignedFeed: only a fresh, signature-bound Windows stable descriptor
// from the pinned signer can select the exact archive and checksum (17 §5.1).
func TestRule17SignedFeed(t *testing.T) {
	now := time.Unix(2000000, 0)
	pub, k, e := ed25519.GenerateKey(nil)
	if e != nil {
		t.Fatal(e)
	}
	sign := func(r Release) []byte {
		b, _ := json.Marshal(r)
		v, _ := json.Marshal(Envelope{b, ed25519.Sign(k, b)})
		return v
	}
	r := Release{Product, "1.3.3", strings.Repeat("a", 64), 1234, now.Unix(), now.Unix() + 3600}
	b := sign(r)
	if got, e := Verify(b, pub, now); e != nil || got != r {
		t.Fatal(got, e)
	}
	if _, e := Verify(b, pub, now.Add(time.Hour)); e == nil {
		t.Fatal("expired")
	}
	if _, e := Verify(b, pub, now.Add(-time.Hour)); e == nil {
		t.Fatal("future")
	}
	if _, e := Verify(b, make([]byte, 32), now); e == nil {
		t.Fatal("wrong key")
	}
	var env Envelope
	if e = json.Unmarshal(b, &env); e != nil {
		t.Fatal(e)
	}
	env.Payload = []byte(strings.Replace(string(env.Payload), "1.3.3", "1.3.4", 1))
	tampered, _ := json.Marshal(env)
	if _, e = Verify(tampered, pub, now); e == nil {
		t.Fatal("edited version")
	}
	for _, change := range []func(*Release){
		func(r *Release) { r.Product = "other" },
		func(r *Release) { r.Version = "1.3.4-network.1" },
		func(r *Release) { r.Version = "../1" },
		func(r *Release) { r.Digest = "bad" },
		func(r *Release) { r.Size = 0 },
		func(r *Release) { r.Size = 201 << 20 },
		func(r *Release) { r.Expires += 100 * 86400 },
	} {
		v := r
		change(&v)
		if _, e := Verify(sign(v), pub, now); e == nil {
			t.Fatal(v)
		}
	}
}

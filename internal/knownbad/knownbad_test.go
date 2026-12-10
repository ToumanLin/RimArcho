package knownbad

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"time"
)

const sample = `{"version":1,"published":"2026-12-06T10:00:00Z","entries":[
 {"workshop":"100","sha256":"` + "0000000000000000000000000000000000000000000000000000000000000001" + `","name":"A","reason":"adds a loader","source":"https://example.test/a"}]}`

func sign(t *testing.T, priv ed25519.PrivateKey, b []byte) []byte {
	t.Helper()
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, b)) + "\n")
}

func TestVerify(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	sig := sign(t, priv, []byte(sample))
	l, err := Verify([]byte(sample), sig, pub)
	if err != nil || len(l.Entries) != 1 || l.Entries[0].Workshop != "100" || !l.Published.Equal(time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("Verify = %+v, %v", l, err)
	}
	if _, err := Verify([]byte(sample), sig, other); err == nil {
		t.Fatal("another key's signature passed")
	}
	if _, err := Verify([]byte(sample+" "), sig, pub); err == nil {
		t.Fatal("a changed list passed")
	}
	if _, err := Verify([]byte(sample), []byte("not base64"), pub); err == nil {
		t.Fatal("a broken signature passed")
	}
	if _, err := Verify([]byte(sample), sig, nil); err != ErrNoKey {
		t.Fatalf("no key = %v", err)
	}
}

func TestKey(t *testing.T) {
	if _, err := Key(""); err != ErrNoKey {
		t.Fatalf("empty key = %v", err)
	}
	if _, err := Key("AAAA"); err == nil {
		t.Fatal("a short key passed")
	}
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	k, err := Key(base64.StdEncoding.EncodeToString(pub))
	if err != nil || !bytes.Equal(k, pub) {
		t.Fatalf("Key = %v, %v", k, err)
	}
	if PublicKey != "" {
		if _, err := Key(PublicKey); err != nil {
			t.Fatalf("the embedded key: %v", err)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	for name, doc := range map[string]string{
		"no version":   `{"published":"2026-12-06T10:00:00Z","entries":[]}`,
		"newer format": `{"version":2,"published":"2026-12-06T10:00:00Z","entries":[]}`,
		"no time":      `{"version":1,"entries":[]}`,
		"no subject":   `{"version":1,"published":"2026-12-06T10:00:00Z","entries":[{"reason":"x"}]}`,
		"bad workshop": `{"version":1,"published":"2026-12-06T10:00:00Z","entries":[{"workshop":"12a","reason":"x"}]}`,
		"upper sha":    `{"version":1,"published":"2026-12-06T10:00:00Z","entries":[{"sha256":"` + strings.Repeat("A", 64) + `","reason":"x"}]}`,
		"no reason":    `{"version":1,"published":"2026-12-06T10:00:00Z","entries":[{"workshop":"1"}]}`,
		"two lines":    `{"version":1,"published":"2026-12-06T10:00:00Z","entries":[{"workshop":"1","reason":"a\nb"}]}`,
		"long reason":  `{"version":1,"published":"2026-12-06T10:00:00Z","entries":[{"workshop":"1","reason":"` + strings.Repeat("x", 301) + `"}]}`,
		"not json":     `{`,
	} {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
	if l, err := Parse([]byte(`{"version":1,"published":"2026-12-06T10:00:00Z","entries":[],"later":"field"}`)); err != nil || len(l.Entries) != 0 {
		t.Fatalf("an empty list with an unknown field = %v, %v", l, err)
	}
}

// The embedded key verifies the first published list (2026-12-06, the four re-uploads):
// a build whose key does not match what the maintainer signs fetches nothing usable.
func TestPublishedListVerifies(t *testing.T) {
	key, err := Key(PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := os.ReadFile("testdata/published-2026-12-06_zh-CN.json")
	sig, _ := os.ReadFile("testdata/published-2026-12-06_zh-CN.json.sig")
	l, err := Verify(list, sig, key)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Entries) != 4 {
		t.Fatalf("%d entries", len(l.Entries))
	}
	list[len(list)/2] ^= 1
	if _, err := Verify(list, sig, key); err == nil {
		t.Fatal("a changed list verified")
	}
}

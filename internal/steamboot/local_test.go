package steamboot

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"io"
	"net/http"
	"strings"
	"testing"
)

// TestRule17PublicBlock: 17 §2.2. Only the assigned anonymous cache gets a
// delivery query. Reject redirects, mismatched chunks and incomplete replies.
func TestRule17PublicBlock(t *testing.T) {
	const h = "st.dl.eccdnx.com"
	key := make([]byte, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte("synthetic workshop")
	zippedData := zipped(t, plain)
	n := 16 - len(zippedData)%16
	padded := append(zippedData, bytes.Repeat([]byte{byte(n)}, n)...)
	iv := make([]byte, 16)
	wire := make([]byte, len(padded)+16)
	block.Encrypt(wire[:16], iv)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(wire[16:], padded)
	item := func(b []byte) msg {
		digest := sha1.Sum(b)
		return msg(nil).str(1, string(digest[:])).num(4, uint64(len(plain))).num(5, uint64(len(wire)))
	}
	calls := 0
	status := 200
	body := wire
	client := *chunkClient
	client.Transport = studyTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != h || r.URL.RawQuery != "fixture=ok" || !strings.HasPrefix(r.URL.Path, "/depot/294100/chunk/") || len(r.Header) != 0 {
			t.Fatal("unexpected cache request")
		}
		return &http.Response{StatusCode: status, ContentLength: int64(len(wire)), Header: http.Header{"Location": {"http://invalid.example/"}}, Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
	})
	get := func(name, q string, b []byte) bool {
		out, e := localBlock(context.Background(), &client, name, q, key, item(b))
		return e == nil && bytes.Equal(out, plain)
	}
	if get(h+".invalid", "fixture=ok", plain) || get(h, "", plain) || get(h, "x\n", plain) || calls != 0 {
		t.Fatal("unexpected destination or query")
	}
	if !get(h, "?fixture=ok", plain) || get(h, "fixture=ok", []byte("different content")) {
		t.Fatal("wrong digest check")
	}
	body = wire[:len(wire)-1]
	if get(h, "fixture=ok", plain) {
		t.Fatal("accepted truncated chunk")
	}
	body = append([]byte(nil), wire...)
	body[17] ^= 1
	if get(h, "fixture=ok", plain) {
		t.Fatal("accepted changed wire data")
	}
	status = 302
	if get(h, "fixture=ok", plain) || calls != 5 {
		t.Fatal("redirect followed")
	}
}

// Package releasefeed verifies independent Windows stable release metadata.
// Only a build-time key is trusted. Transport and downloaded bytes supply no keys.
package releasefeed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"time"
)

const Preview = "rimarcho/windows-amd64/network/1"
const Product = "rimarcho/windows-amd64/stable/1"
const limit = 4096

var ErrInvalid = errors.New("invalid or expired signed release")
var network = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.[1-9][0-9]*-network\.[1-9][0-9]*$`)
var version = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

type Release struct {
	Product string `json:"product"`
	Version string `json:"version"`
	Digest  string `json:"sha256"`
	Size    int64  `json:"bytes"`
	Issued  int64  `json:"issued"`
	Expires int64  `json:"expires"`
}
type Envelope struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

func Verify(b []byte, key ed25519.PublicKey, now time.Time) (Release, error) {
	return VerifyFor(b, key, now, Product)
}
func VerifyFor(b []byte, key ed25519.PublicKey, now time.Time, product string) (Release, error) {
	var env Envelope
	var r Release
	if len(b) > limit || len(key) != ed25519.PublicKeySize || json.Unmarshal(b, &env) != nil || !ed25519.Verify(key, env.Payload, env.Signature) {
		return r, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(env.Payload))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || d.Decode(new(any)) != io.EOF {
		return Release{}, ErrInvalid
	}
	digest, e := hex.DecodeString(r.Digest)
	valid := product == Product && version.MatchString(r.Version) || product == Preview && network.MatchString(r.Version)
	if r.Product != product || !valid || len(r.Version) > 40 || e != nil || len(digest) != 32 || r.Size <= 0 || r.Size > 200<<20 {
		return Release{}, ErrInvalid
	}
	if r.Issued <= 0 || r.Issued > now.Unix()+300 || r.Expires <= now.Unix() || r.Expires <= r.Issued || r.Expires-r.Issued > 90*86400 {
		return Release{}, ErrInvalid
	}
	return r, nil
}

func Read(ctx context.Context, endpoint string, key ed25519.PublicKey, transport http.RoundTripper) (Release, error) {
	return ReadFor(ctx, endpoint, key, transport, Product)
}
func ReadFor(ctx context.Context, endpoint string, key ed25519.PublicKey, transport http.RoundTripper, product string) (Release, error) {
	c := http.Client{Timeout: 9 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if e != nil || req.URL.Scheme != "https" || req.URL.User != nil {
		return Release{}, ErrInvalid
	}
	resp, e := c.Do(req)
	if e != nil {
		return Release{}, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Release{}, ErrInvalid
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if e != nil {
		return Release{}, e
	}
	return VerifyFor(b, key, time.Now(), product)
}

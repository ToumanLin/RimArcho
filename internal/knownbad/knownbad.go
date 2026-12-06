// Package knownbad reads the signed known-bad list RimArcho distributes (05 §5.7, 17 §5.1):
// its format, its detached Ed25519 signature and the bundle mirrored on Lanzou. It imports no
// other internal package; fetching and matching are the app's (app/knownbad*.go).
package knownbad

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const (
	// ListName and SigName are the release assets: the list's exact bytes and the signature of
	// those bytes (base64 of the 64-byte Ed25519 signature, one line).
	ListName = "known-bad.json"
	SigName  = ListName + ".sig"
	// ReleaseTag is the GitHub release that carries the two assets: a release of its own,
	// marked prerelease and never latest, so the self-update check never sees it (17 §5.1).
	ReleaseTag = "known-bad"
	// DefaultBase is where the assets are downloaded from.
	DefaultBase = "https://github.com/ToumanLin/RimArcho/releases/download/" + ReleaseTag + "/"
	// FormatVersion is the list format this RimArcho reads.
	FormatVersion = 1
	MaxList       = 1 << 20
	MaxSig        = 1 << 10
	MaxBundle     = MaxList + MaxSig + 64<<10
	maxReason     = 300
)

// PublicKey is the maintainer's Ed25519 public key: base64 of its 32 bytes, printed by
// `node scripts/knownbad.mjs keygen`. Empty means this build has no key: RimArcho fetches no
// list and uses only the player's own known-bad.json.
var PublicKey = "cxo5Sc64ekwvWvdhFdmdK3A9OHkLU2N1Vq7BpIC2PQU="

// Entry is one listed Mod or file. A Workshop ID, a SHA-256 or both; a reason always.
type Entry struct {
	Workshop string `json:"workshop,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	Name     string `json:"name,omitempty"`
	Reason   string `json:"reason"`
	Source   string `json:"source,omitempty"` // who confirmed it (a link)
}

// List is a parsed list.
type List struct {
	Version   int       `json:"version"`
	Published time.Time `json:"published"`
	Entries   []Entry   `json:"entries"`
}

// ErrNoKey: this build carries no public key.
var ErrNoKey = errors.New("this RimArcho has no key for the signed known-bad list")

// Key decodes a base64 public key; an empty one is ErrNoKey.
func Key(b64 string) (ed25519.PublicKey, error) {
	if strings.TrimSpace(b64) == "" {
		return nil, ErrNoKey
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("the known-bad list's public key is not 32 bytes of base64")
	}
	return ed25519.PublicKey(b), nil
}

var (
	workshopID = regexp.MustCompile(`^[0-9]{1,20}$`)
	sha256Hex  = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Parse reads a list and checks its form: format version, publication time, and for each
// entry a Workshop ID or a lowercase SHA-256 and a one-line reason.
func Parse(b []byte) (*List, error) {
	if len(b) > MaxList {
		return nil, fmt.Errorf("the list is over %d bytes", MaxList)
	}
	var l List
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, fmt.Errorf("the list is not valid JSON: %w", err)
	}
	switch {
	case l.Version == 0:
		return nil, errors.New("the list has no format version")
	case l.Version != FormatVersion:
		return nil, fmt.Errorf("the list has format %d; this RimArcho reads format %d", l.Version, FormatVersion)
	case l.Published.IsZero():
		return nil, errors.New("the list has no publication time")
	}
	for i, e := range l.Entries {
		at := fmt.Sprintf("entry %d", i+1)
		if e.Workshop == "" && e.SHA256 == "" {
			return nil, fmt.Errorf("%s names neither a Workshop ID nor a SHA-256", at)
		}
		if e.Workshop != "" && !workshopID.MatchString(e.Workshop) {
			return nil, fmt.Errorf("%s: Workshop ID %q is not digits", at, e.Workshop)
		}
		if e.SHA256 != "" && !sha256Hex.MatchString(e.SHA256) {
			return nil, fmt.Errorf("%s: SHA-256 %q is not 64 lowercase hexadecimal digits", at, e.SHA256)
		}
		if strings.TrimSpace(e.Reason) == "" || strings.ContainsAny(e.Reason, "\r\n") || len(e.Reason) > maxReason {
			return nil, fmt.Errorf("%s: the reason must be one line of at most %d bytes", at, maxReason)
		}
	}
	return &l, nil
}

// ParseSig reads a signature file.
func ParseSig(sig []byte) ([]byte, error) {
	if len(sig) > MaxSig {
		return nil, errors.New("the signature file is too large")
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || len(b) != ed25519.SignatureSize {
		return nil, errors.New("the signature is not 64 bytes of base64")
	}
	return b, nil
}

// Verify checks sig over the exact bytes of list with key, then parses the list. A list is
// never parsed before its signature is checked.
func Verify(list, sig []byte, key ed25519.PublicKey) (*List, error) {
	if len(key) != ed25519.PublicKeySize {
		return nil, ErrNoKey
	}
	s, err := ParseSig(sig)
	if err != nil {
		return nil, err
	}
	if !ed25519.Verify(key, list, s) {
		return nil, errors.New("the signature does not match the list")
	}
	return Parse(list)
}

// BundleName is the Lanzou file of a list published at t: Lanzou takes no .json files, so
// the two assets go up in one ZIP, named by time so the newest sorts last.
func BundleName(t time.Time) string {
	return "known-bad-" + t.UTC().Format("20060102-1504") + ".zip"
}

var bundleName = regexp.MustCompile(`^known-bad-[0-9]{8}-[0-9]{4}\.zip$`)

// IsBundleName reports a Lanzou bundle's name.
func IsBundleName(name string) bool { return bundleName.MatchString(name) }

// ReadBundle takes the list and its signature out of a bundle's bytes.
func ReadBundle(b []byte) (list, sig []byte, err error) {
	if len(b) > MaxBundle {
		return nil, nil, errors.New("the bundle is too large")
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, nil, fmt.Errorf("the bundle is not a ZIP: %w", err)
	}
	for _, f := range z.File {
		var limit int64
		var into *[]byte
		switch f.Name {
		case ListName:
			limit, into = MaxList, &list
		case SigName:
			limit, into = MaxSig, &sig
		default:
			continue
		}
		if *into != nil {
			return nil, nil, fmt.Errorf("the bundle has %s twice", f.Name)
		}
		r, err := f.Open()
		if err != nil {
			return nil, nil, err
		}
		data, err := io.ReadAll(io.LimitReader(r, limit+1))
		r.Close()
		if err != nil {
			return nil, nil, err
		}
		if int64(len(data)) > limit {
			return nil, nil, fmt.Errorf("%s in the bundle is too large", f.Name)
		}
		*into = data
	}
	if list == nil || sig == nil {
		return nil, nil, fmt.Errorf("the bundle lacks %s or %s", ListName, SigName)
	}
	return list, sig, nil
}

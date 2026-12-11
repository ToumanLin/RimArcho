package feedback

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
)

// Shared Mod facts (16 §2.14 "Shared Mod facts"; GitHub #46): public facts about Workshop items, read from the items this install has, sent under
// the install's random ID (NewID) once the player agreed. The corpus checks each one against
// the item itself before using it (RimArcho-corpus scripts/facts.py).
//
//	pkg   A = Workshop id, B = packageId, C = the item's time_updated (Unix seconds)
//	pack  A = the pack's Workshop id, B = the Workshop id of the Mod it translates,
//	      C = the language key (langpack.Key)
type Fact struct {
	Kind string `json:"kind"`
	A    string `json:"a"`
	B    string `json:"b"`
	C    string `json:"c"`
}

// FactSet numbers the kinds of facts sent; a yes to sharing holds only for the set it was
// given for (raise it when a kind is added).
const FactSet = 1

// FactsPerDay is how many facts an install sends a day at most.
const FactsPerDay = 5

// Facts is one upload: the install ID and up to FactsPerDay facts.
type Facts struct {
	Format int    `json:"format"`
	ID     string `json:"id"`
	Facts  []Fact `json:"facts"`
}

var (
	digits   = regexp.MustCompile(`^[0-9]{1,20}$`)
	pkgRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}$`)
	langKeyR = regexp.MustCompile(`^[a-z]{2,40}$`)
)

// Valid reports whether f is a fact of a known kind with well-formed parts; anything else
// is never sent (the relay checks the same).
func (f Fact) Valid() bool {
	switch f.Kind {
	case "pkg":
		return digits.MatchString(f.A) && pkgRe.MatchString(f.B) && digits.MatchString(f.C)
	case "pack":
		return digits.MatchString(f.A) && digits.MatchString(f.B) && f.A != f.B && langKeyR.MatchString(f.C)
	}
	return false
}

// Key identifies a fact (the time_updated of a pkg fact included: a new version is a new fact).
func (f Fact) Key() string { return f.Kind + "|" + f.A + "|" + f.B + "|" + f.C }

// Body is the exact text sent and shown in "what is sent".
func (u Facts) Body() string {
	if u.Facts == nil {
		u.Facts = []Fact{}
	}
	b, _ := json.MarshalIndent(u, "", "  ")
	return string(b)
}

// FactsURL is the relay's facts route beside the usage count's.
func FactsURL() string {
	p := PingURL()
	if p == "" {
		return ""
	}
	return pingBase(p) + "/facts"
}

func postFacts(ctx context.Context, client *http.Client, endpoint, agent, body string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader([]byte(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", agent)
	return client.Do(req)
}

// SendFacts posts body (Facts.Body) like SendPing: 2xx is success, a network error or 5xx
// is ErrPingRetry, anything else a final RelayError for today.
func SendFacts(ctx context.Context, client *http.Client, endpoint, agent, body string) error {
	if !strings.HasSuffix(endpoint, "/facts") {
		return errors.New("not a facts route")
	}
	if err := relayAddress(endpoint); err != nil {
		return err
	}
	if client == nil {
		client = http.DefaultClient
	}
	res, err := postFacts(ctx, client, endpoint, agent, body)
	if m := mainlandRetry(ctx, endpoint, "/facts", err); m != "" {
		// 17 §2.2 "Mainland ingress": the relay was not reached; one try through the ingress
		if r, mErr := postFacts(ctx, mainlandClient(), m, agent, body); mErr == nil {
			res, err = r, nil
		}
	}
	if err != nil {
		return errors.Join(ErrPingRetry, err)
	}
	res.Body.Close()
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	case res.StatusCode >= 500:
		return errors.Join(ErrPingRetry, &RelayError{Status: res.StatusCode, Code: http.StatusText(res.StatusCode)})
	}
	return &RelayError{Status: res.StatusCode, Code: http.StatusText(res.StatusCode)}
}

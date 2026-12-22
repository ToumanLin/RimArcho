package feedback

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

type deliveryIntentKey struct{}

// WithDeliveryIntent binds clicks for an unchanged editor draft, even when a
// generated attachment changes in the background. The pending snapshot is held
// in memory only, and terminal responses release it.
func WithDeliveryIntent(ctx context.Context, form any) context.Context {
	b, err := json.Marshal(form)
	if err != nil {
		return ctx
	}
	return context.WithValue(ctx, deliveryIntentKey{}, sha256.Sum256(b))
}

type deliverySnapshot struct {
	id   string
	body []byte
}

var deliveryCache = struct {
	sync.Mutex
	pending map[string]deliverySnapshot
}{pending: make(map[string]deliverySnapshot)}

func pendingDelivery(ctx context.Context, body []byte) (string, deliverySnapshot, error) {
	fingerprint := sha256.Sum256(body)
	if intent, ok := ctx.Value(deliveryIntentKey{}).([32]byte); ok {
		fingerprint = intent
	}
	key := hex.EncodeToString(fingerprint[:])
	deliveryCache.Lock()
	defer deliveryCache.Unlock()
	if s, ok := deliveryCache.pending[key]; ok {
		return key, s, nil
	}
	if len(deliveryCache.pending) >= 32 {
		return "", deliverySnapshot{}, &RelayError{Status: 409, Code: "delivery_pending"}
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", deliverySnapshot{}, err
	}
	s := deliverySnapshot{id: fmt.Sprintf("%012x-%x", time.Now().UnixMilli(), nonce), body: body}
	deliveryCache.pending[key] = s
	return key, s, nil
}

func finishDelivery(key, id string) {
	deliveryCache.Lock()
	defer deliveryCache.Unlock()
	if deliveryCache.pending[key].id == id {
		delete(deliveryCache.pending, key)
	}
}

type issueReceipt struct {
	Sent
	ReplyToken string `json:"token"`
}

type deliveryResponse struct {
	status int
	Issues []issueReceipt `json:"issues"`
	Error  string         `json:"error"`
}

type deliveryRequest struct {
	endpoint *url.URL
	agent    string
	snapshot deliverySnapshot
}

func (r deliveryRequest) roundTrip(ctx context.Context, do deliveryDo, timeout time.Duration) (deliveryResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint.String(), bytes.NewReader(r.snapshot.body))
	if err != nil {
		return deliveryResponse{}, err
	}
	req.Header.Set("User-Agent", r.agent)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", r.snapshot.id)
	// The explicit transport loop owns all retries.
	req.GetBody = nil
	res, err := do(req)
	if err != nil {
		return deliveryResponse{}, err
	}
	defer res.Body.Close()
	out := deliveryResponse{status: res.StatusCode}
	b, err := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
	if err != nil {
		return out, err
	}
	if len(b) > 64<<10 || json.Unmarshal(b, &out) != nil {
		if out.status == http.StatusOK {
			return out, io.ErrUnexpectedEOF
		}
		out.Error = http.StatusText(out.status)
	}
	return out, nil
}

var deliveryTCP = netcfg.FeedbackTCP(nil, "")

func sendOfficial(ctx context.Context, target *url.URL, agent string, in any, want int) ([]Sent, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	key, snapshot, err := pendingDelivery(ctx, body)
	if err != nil {
		return nil, err
	}
	req := deliveryRequest{endpoint: target, agent: agent, snapshot: snapshot}
	res, err := req.attempt(ctx, strictClient(deliveryTCP).Do, req.alternate)
	res, err = req.viaMainland(ctx, res, err)
	if err != nil {
		return nil, &RelayError{Status: 202, Code: "delivery_pending"}
	}
	return deliveryOutcome(res, key, snapshot.id, want)
}

func (r deliveryRequest) attempt(ctx context.Context, standard deliveryDo, alternate func(context.Context) (deliveryResponse, error)) (deliveryResponse, error) {
	res, err := r.roundTrip(ctx, standard, 7*time.Second)
	if err != nil && (res.status == 0 || res.status == http.StatusOK) &&
		ctx.Err() == nil && reachabilityError(err) {
		alt, altErr := alternate(ctx)
		if !errors.Is(altErr, errProxyDelivery) {
			return alt, altErr
		}
	}
	return res, err
}

func deliveryOutcome(r deliveryResponse, key, id string, want int) ([]Sent, error) {
	var sent []Sent
	for _, i := range r.Issues {
		if i.Number > 0 && i.URL != "" && (i.ReplyToken != "" || i.Follow) {
			i.Sent.Token = i.ReplyToken
			sent = append(sent, i.Sent)
		}
	}
	if r.status == http.StatusOK && r.Error == "" && len(sent) == want {
		finishDelivery(key, id)
		return sent, nil
	}
	switch r.Error {
	case "slow_down", "ip_daily", "daily", "too_long", "empty", "bad_json", "github", "delivery_quota_unknown", "follow_gone":
		// These replies are terminal; any confirmed prefix can be removed from the editor.
		finishDelivery(key, id)
		return sent, &RelayError{Status: r.status, Code: r.Error}
	case "delivery_unconfirmed", "delivery_key_invalid", "idempotency_conflict":
		return nil, &RelayError{Status: r.status, Code: "delivery_unconfirmed"}
	default:
		// A pending batch must stay intact for its next click to reuse the key.
		return nil, &RelayError{Status: 202, Code: "delivery_pending"}
	}
}

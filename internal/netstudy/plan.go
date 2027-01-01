package netstudy

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/ToumanLin/RimArcho/internal/releasefeed"
	"time"
)

// Order is fixed: CM, CDN, Release, Raw, Workshop, Beijing. No endpoint,
// code, timeout, quota or client identifier can be supplied by the plan.
type Plan struct {
	Revision int64  `json:"revision"`
	Until    int64  `json:"until"`
	Weights  [6]int `json:"weights"`
}

const Domain = "RimArcho.study.v1:"

var ErrPlan = errors.New("invalid study plan")

func Default() Plan { return Plan{Weights: [6]int{2, 5, 5, 2, 3, 2}} }

func Verify(b []byte, now time.Time) (Plan, error) {
	key, _ := hex.DecodeString(releasefeed.PublicKey)
	return verify(b, key, now)
}
func verify(b []byte, key ed25519.PublicKey, now time.Time) (Plan, error) {
	var env releasefeed.Envelope
	var p Plan
	if len(b) > 2048 || json.Unmarshal(b, &env) != nil || !ed25519.Verify(key, append([]byte(Domain), env.Payload...), env.Signature) || json.Unmarshal(env.Payload, &p) != nil {
		return Plan{}, ErrPlan
	}
	canonical, _ := json.Marshal(p)
	if string(canonical) != string(env.Payload) || p.Revision <= 0 || p.Revision > 99999999 || p.Until <= now.Unix() || p.Until > now.Add(31*24*time.Hour).Unix() {
		return Plan{}, ErrPlan
	}
	for _, w := range p.Weights {
		if w < 0 || w > 100 {
			return Plan{}, ErrPlan
		}
	}
	return p, nil
}

func (p Plan) pick(draw func(int) int) (selected [6]bool) {
	for range 2 {
		total := 0
		for _, w := range p.Weights {
			total += w
		}
		if total == 0 {
			break
		}
		n := draw(total)
		for i, w := range p.Weights {
			n -= w
			if n < 0 {
				selected[i] = true
				p.Weights[i] = 0
				if i == 1 || i == 4 {
					p.Weights[0] = 0
				}
				if i == 0 {
					p.Weights[1] = 0
					p.Weights[4] = 0
				}
				break
			}
		}
	}
	return
}

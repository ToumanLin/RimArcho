package main

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netstudy"
	"github.com/ToumanLin/RimArcho/internal/releasefeed"
)

// Only the canonical six weights are signed, never arbitrary input bytes.
// A distinct domain prevents the plan from being a valid release envelope.
func studyPlan(args []string) bool {
	if len(args) < 2 || args[1] != "study-plan" {
		return false
	}
	if len(args) != 9 {
		panic("study-plan REVISION CM CDN RELEASE RAW WORKSHOP BEIJING")
	}
	var p netstudy.Plan
	n, e := strconv.ParseInt(args[2], 10, 64)
	check(e)
	if n < 1 || n > 99999999 {
		panic("revision out of range")
	}
	p.Revision = n
	now := time.Now()
	p.Until = now.Add(14 * 24 * time.Hour).Unix()
	for i := range p.Weights {
		w, e := strconv.Atoi(args[3+i])
		check(e)
		if w < 0 || w > 100 {
			panic("weight out of range")
		}
		p.Weights[i] = w
	}
	data, e := json.Marshal(p)
	check(e)
	sealed, e := os.ReadFile(filepath.Join(os.Getenv("LOCALAPPDATA"), "RimArchoPublisher", "stable-v1.dpapi"))
	check(e)
	key := ed25519.NewKeyFromSeed(protect(sealed, true))
	defer clear(key)
	envelope, e := json.Marshal(releasefeed.Envelope{Payload: data, Signature: ed25519.Sign(key, append([]byte(netstudy.Domain), data...))})
	check(e)
	_, e = netstudy.Verify(envelope, now)
	check(e)
	fmt.Println(string(envelope))
	return true
}

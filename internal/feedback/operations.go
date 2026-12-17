package feedback

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

const operationPath = "/transport-research/operations/v1"

// Validate before serializing: even a programming error must not leak a raw
// location, account, link or exception to the aggregate endpoint.
func validOperation(p netcfg.Performance) bool {
	times := []string{"na", "lt250ms", "lt1s", "lt3s", "lt10s", "lt60s", "gte60s"}
	for _, v := range []string{p.DNS, p.Connect, p.TLS, p.First, p.Total, p.Gap} {
		if !slices.Contains(times, v) {
			return false
		}
	}
	sizes := []string{"na", "zero", "lt64k", "lt1m", "lt16m", "lt256m", "gte256m"}
	return p.Total != "na" && slices.Contains(sizes, p.Size) && slices.Contains(sizes, p.Rate) &&
		slices.Contains([]string{"github", "gitlab", "loverslab", "steam"}, p.Source) &&
		slices.Contains([]string{"readme", "page", "refs", "archive", "clone", "file", "image"}, p.Operation) &&
		slices.Contains([]string{"network", "validated", "local", "offline"}, p.Cache) &&
		slices.Contains([]string{"ok", "error", "dns", "connect", "tls", "headers", "body", "http", "redirect", "canceled"}, p.Result) &&
		slices.Contains([]string{"na", "h1", "h2", "h3"}, p.HTTP) && slices.Contains([]string{"na", "v4", "v6"}, p.Family) &&
		slices.Contains([]string{"na", "0", "1", "2+"}, p.Retries)
}

func UploadOperation(ctx context.Context, p netcfg.Performance) error {
	if !validOperation(p) {
		return errors.New("invalid operation bands")
	}
	b, err := json.Marshal(p)
	if err != nil || len(b) > 1024 {
		return errors.New("invalid operation size")
	}
	// Not a TransferTransport: neither its request nor its failures are observed.
	t := netcfg.FeedbackTCP(nil, "")
	defer t.CloseIdleConnections()
	status, err := postStudy(ctx, strictClient(t), researchOrigin+operationPath, b)
	if err != nil || status != http.StatusNoContent {
		return errors.New("operation report not accepted")
	}
	return nil
}

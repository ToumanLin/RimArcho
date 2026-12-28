package feedback

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

const operationPath = "/transport-research/operations/v1"

// Validate before serializing: even a programming error must not leak a raw
// location, account, link or exception to the aggregate endpoint.
func validOperation(p netcfg.Performance) bool {
	if !operationExtras(p) {
		return false
	}
	if p.LanguageGroup != "" && p.LanguageGroup != "zh-Hans" && p.LanguageGroup != "other" {
		return false
	}
	times := []string{"na", "lt250ms", "lt1s", "lt3s", "lt10s", "lt60s", "gte60s"}
	if p.SteamKind != "" || p.Metadata != "" || p.Verify != "" || p.Stalls != "" {
		counts := []string{"0", "1", "2+"}
		if p.Operation != "connector" || (p.SteamKind != "workshop" && p.SteamKind != "game") ||
			!slices.Contains(times, p.Metadata) || !slices.Contains(times, p.Verify) ||
			!slices.Contains(counts, p.Stalls) || !slices.Contains(counts, p.Retries) {
			return false
		}
	}
	for _, v := range []string{p.DNS, p.Connect, p.TLS, p.First, p.Total, p.Gap} {
		if !slices.Contains(times, v) {
			return false
		}
	}
	sizes := []string{"na", "zero", "lt64k", "lt1m", "lt16m", "lt256m", "gte256m"}
	if p.Operation == "connector" {
		if p.Source != "steam" || p.Cache != "network" || !slices.Contains(times, p.Login) || !slices.Contains(times, p.Manifest) || !slices.Contains(sizes, p.Repeated) || !slices.Contains([]string{"0", "1", "2+"}, p.Switches) || !slices.Contains([]string{"0", "1", "2-9", "10-99", "100+"}, p.Chunks) {
			return false
		}
	} else if p.Login != "" || p.Manifest != "" || p.Switches != "" || p.Chunks != "" || p.Repeated != "" {
		return false
	}
	return validOperationResult(p, sizes)
}
func validOperationResult(p netcfg.Performance, sizes []string) bool {
	results := []string{"ok", "error", "dns", "connect", "tls", "headers", "body", "http", "redirect", "external", "canceled", "challenge", "auth", "invalid", "resumed", "restarted"}
	if p.Operation == "connector" {
		results = []string{"ok", "login", "metadata", "manifest", "chunks", "integrity", "canceled"}
	}
	if p.Operation == "delivery" || p.Operation == "workshop" {
		results = []string{"ok", "error", "canceled", "invalid", "external", "local", "partial"}
	}
	if p.Operation == "reachability" {
		if p.Source != "gitgud" || p.Cache != "network" || p.Size != "na" || p.Rate != "na" || p.Retries != "0" {
			return false
		}
		results = []string{"ok", "redirect", "forbidden", "limited", "challenge", "http", "error", "dns", "connect", "tls", "headers"}
	}
	if p.Operation == "browser-file" && (p.Source != "loverslab" || p.Cache != "network" || !slices.Contains([]string{"ok", "error", "external", "canceled"}, p.Result)) {
		return false
	}
	if p.Operation != "delivery" && p.Result == "external" && (p.Source != "loverslab" || (p.Operation != "file" && p.Operation != "browser-file") || p.Cache != "network") {
		return false
	}
	if (p.Result == "resumed" || p.Result == "restarted") && (p.Operation != "file" || p.Cache != "network") {
		return false
	}
	return p.Total != "na" && slices.Contains(sizes, p.Size) && slices.Contains(sizes, p.Rate) &&
		slices.Contains([]string{"github", "gitlab", "gitgud", "loverslab", "steam"}, p.Source) &&
		slices.Contains([]string{"readme", "page", "refs", "archive", "clone", "release-api", "release-asset", "git-update", "file", "browser-file", "reachability", "image", "connector", "delivery", "workshop"}, p.Operation) &&
		slices.Contains([]string{"network", "validated", "local", "offline"}, p.Cache) &&
		slices.Contains(results, p.Result) &&
		slices.Contains([]string{"na", "h1", "h2", "h3"}, p.HTTP) && slices.Contains([]string{"na", "v4", "v6"}, p.Family) &&
		slices.Contains([]string{"na", "0", "1", "2+"}, p.Retries)
}

func UploadOperation(ctx context.Context, p netcfg.Performance) error {
	if testing.Testing() {
		return errors.New("live operation telemetry disabled in tests")
	}
	p.LanguageGroup = NetworkLanguageGroup()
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

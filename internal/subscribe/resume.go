package subscribe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

const maxSiteFile int64 = 8 << 30

var errPartial = errors.New("incomplete file")

func strongValidator(tag string) bool {
	return len(tag) >= 2 && len(tag) <= 256 && tag[0] == '"' && tag[len(tag)-1] == '"' && !strings.ContainsAny(tag[1:len(tag)-1], "\" \t\r\n")
}

// Resume only an interrupted, validator-bound GET in the same session. Neither
// the URL nor any credential or partial-file manifest is persisted. A server
// ignoring If-Range returns a complete 200, never bytes to append.
func receiveFile(ctx context.Context, f *os.File, first *http.Response, a siteAction, resume func(string, string) (*http.Response, error)) error {
	total := first.ContentLength
	if total > maxSiteFile {
		return errPartial
	}
	n, err := io.Copy(f, io.LimitReader(first.Body, maxSiteFile+1))
	if n > maxSiteFile || ctx.Err() != nil {
		return errPartial
	}
	if err == nil && (total <= 0 || total == n) {
		return nil
	}
	tag := first.Header.Get("ETag")
	if !resumable(first, a, n, total, tag) {
		return errPartial
	}
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		var disk *os.PathError
		if errors.As(err, &disk) {
			return err
		}
	}
	first.Body.Close()
	r, err := resume(fmt.Sprintf("bytes=%d-", n), tag)
	if err != nil {
		return err
	}
	// One fresh GET when the server refuses ranges; never replay an agreement.
	if r.StatusCode == http.StatusRequestedRangeNotSatisfiable && ctx.Err() == nil {
		r.Body.Close()
		r, err = resume("", "")
		if err != nil {
			return err
		}
		if r.StatusCode != http.StatusOK {
			r.Body.Close()
			return errPartial
		}
	}
	defer r.Body.Close()
	outcome := "invalid"
	defer func() { netcfg.TransferOutcome(r, outcome) }()
	if r.Request == nil || r.Request.URL.String() != a.target || r.Uncompressed || r.Header.Get("Content-Encoding") != "" ||
		strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "html") {
		return errPartial
	}
	switch r.StatusCode {
	case http.StatusPartialContent:
		if r.Header.Get("ETag") != tag || r.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", n, total-1, total) {
			return errPartial
		}
	case http.StatusOK:
		if r.ContentLength <= 0 || r.ContentLength > maxSiteFile || r.Header.Get("Content-Range") != "" {
			return errPartial
		}
		if err := f.Truncate(0); err != nil {
			return err
		}
		if _, err := f.Seek(0, 0); err != nil {
			return err
		}
		total = r.ContentLength
		n = 0
	default:
		return errPartial
	}
	need := total - n
	m, err := io.Copy(f, io.LimitReader(r.Body, need+1))
	if err != nil || m != need || ctx.Err() != nil {
		return errPartial
	}
	outcome = "resumed"
	if n == 0 {
		outcome = "restarted"
	}
	return nil
}

func resumable(first *http.Response, a siteAction, n, total int64, tag string) bool {
	return !((a.method != "" && a.method != "GET") || a.agreement != "" || n <= 0 || total <= n ||
		first.Request == nil || first.Request.URL.String() != a.target ||
		!strings.EqualFold(first.Header.Get("Accept-Ranges"), "bytes") ||
		first.Uncompressed || first.Header.Get("Content-Encoding") != "" ||
		!strongValidator(tag))
}

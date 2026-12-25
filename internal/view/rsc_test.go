package view

import (
	"errors"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule16RSCDownloadError: a failed download of RSC says how much is kept, or what may
// help, never the bare error (16 §2.16).
func TestRule16RSCDownloadError(t *testing.T) {
	why := errors.New("HTTP 503")
	kept := RSCError(&app.ConnectorDownloadError{Done: 10 << 20, Total: 50 << 20, Err: why})
	if !strings.Contains(kept, "10.0 MB of 50.0 MB") {
		t.Error(kept)
	}
	if none := RSCError(&app.ConnectorDownloadError{Err: why}); strings.Contains(none, "503") || !strings.Contains(none, "network") {
		t.Error(none)
	}
	if other := RSCError(why); other != "HTTP 503" {
		t.Error(other)
	}
}

package lanzou

import "testing"

// 17 §5.1 "Lanzou resolver": per session at most 24 requests, 6 redirects, 16 folder pages
// and 1 MiB per page (TestDestinationAndResourceLimits checks that each limit holds).
func TestRule17ResolverLimits(t *testing.T) {
	if maxRequests != 24 || maxRedirects != 6 || maxFolderPages != 16 || maxBody != 1<<20 {
		t.Fatalf("limits: %d requests, %d redirects, %d folder pages, %d bytes per page; want 24, 6, 16, 1 MiB", maxRequests, maxRedirects, maxFolderPages, maxBody)
	}
}

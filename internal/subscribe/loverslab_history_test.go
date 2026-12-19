//go:build windows

package subscribe

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/accounts"
)

// A changelog link is not a file action. Two variants of the current release
// remain distinct choices even when their archive names match.
func TestLoversLabChangelogAndVariants(t *testing.T) {
	page := accounts.Site + "files/file/123-fixture/"
	const body = `<script type="application/ld+json">{"@type":"SoftwareApplication","softwareVersion":"2.0"}</script>
        <a href="?do=changelog&amp;revision=1">1.0.zip</a>
        <a href="?do=download&amp;variant=a">current.zip</a>
        <a href="?do=download&amp;variant=b">current.zip</a>`
	info, err := parsePageInfo([]byte(body), page)
	if err != nil || info.Version != "2.0" {
		t.Fatalf("page metadata: %+v, %v", info, err)
	}
	l := &LoversLab{actions: map[string]siteAction{}}
	p, err := parseFixture(t, l, page, body)
	if err != nil || len(p.Files) != 2 {
		t.Fatalf("choices: %+v, %v", p, err)
	}
	seen := map[string]bool{}
	for _, f := range p.Files {
		seen[l.actions[f.ID].target] = true
	}
	for _, variant := range []string{"a", "b"} {
		if !seen[page+"?do=download&variant="+variant] {
			t.Errorf("missing variant %s", variant)
		}
	}
}

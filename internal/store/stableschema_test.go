package store_test

import (
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestStableSchema: StableSchema is not higher than what the newest stable release reads, so
// leaving Network Beta never installs a release that cannot open the data (17 §5.1).
func TestStableSchema(t *testing.T) {
	out, err := hide.Cmd(exec.Command("git", "tag", "--list", "v*", "--sort=-v:refname")).Output()
	if err != nil {
		t.Skip("no git here")
	}
	for _, tag := range strings.Fields(string(out)) {
		if strings.Contains(tag, "-") {
			continue
		}
		src, err := hide.Cmd(exec.Command("git", "show", tag+":internal/store/store.go")).Output()
		m := regexp.MustCompile(`const SchemaVersion = (\d+)`).FindSubmatch(src)
		if err != nil || m == nil {
			t.Skipf("cannot read %s", tag)
		}
		if v, _ := strconv.Atoi(string(m[1])); store.StableSchema > v {
			t.Fatalf("StableSchema is %d, but %s reads schema %d at most", store.StableSchema, tag, v)
		}
		return
	}
	t.Skip("no release tags in this checkout")
}

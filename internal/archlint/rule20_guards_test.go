package archlint

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 20 §3 (14 §3): RimArcho does not depend on the repository's skills/rimworld-probe: no
// non-test file under internal/ or cmd/ (code, embedded guide topics, tool text) names
// skills/ or the skill.
func TestRule20NoDependencyOnProbeSkill(t *testing.T) {
	for _, dir := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(p, "_test.go") || strings.Contains(filepath.ToSlash(p), "/testdata/") {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if s := string(b); strings.Contains(s, "rimworld-probe") || strings.Contains(s, "skills/") {
				t.Errorf("%s names the rimworld-probe skill", p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

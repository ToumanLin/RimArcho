package mcp_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 13 §4.4: on MCP, publish_mod takes only absolute paths (the Mod folder, description and
// image files): a relative one is refused, since an agent does not know the server's folder.
func TestRule13PublishModNeedsAbsolutePaths(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mod := filepath.Join(e.Root, "Beds")
	e.WriteFile(filepath.Join(mod, "About", "About.xml"), "<ModMetaData><name>Synthetic Beds</name><supportedVersions><li>1.6</li></supportedVersions></ModMetaData>")
	cs := connect(t, e)
	for _, c := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"mod": filepath.Join("x", "Beds"), "new_item": true}, "mod must be an absolute folder path"},
		{map[string]any{"mod": mod, "new_item": true, "image_file": "i.png"}, "image_file must be an absolute path"},
		{map[string]any{"mod": mod, "new_item": true, "description_file": "d.txt"}, "description_file must be an absolute path"},
	} {
		if out, isErr := call(t, cs, "publish_mod", c.args); !isErr || !strings.Contains(out, c.want) {
			t.Errorf("publish_mod %v: isError=%v\n%s", c.args, isErr, out)
		}
	}
}

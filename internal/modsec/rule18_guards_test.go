package modsec

import "testing"

// 18 §2 (security scan) and 05 §5.7: media in their usual folders are not opened (opening
// every texture made a first scan nine times slower); the same file outside them is read.
func TestRule18MediaInContentFoldersNotOpened(t *testing.T) {
	r := scan(t, map[string][]byte{"Textures/Things/a.png": pe(), "Sounds/b.ogg": pe()})
	if len(r.Hits) != 0 || len(r.Programs) != 0 {
		t.Fatalf("media in Textures/ and Sounds/ were opened: hits %+v, programs %+v", r.Hits, r.Programs)
	}
	r = scan(t, map[string][]byte{"Assemblies/a.png": pe()})
	wantHit(t, r, RulePrograms, High)
}

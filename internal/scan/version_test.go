package scan

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// scanShapes are the shapes of what a scan keeps for a folder (Kept: Decl, Fingerprint,
// Origin) for each ScanVersion. A rescan keeps an unchanged folder's stored declaration and
// fingerprint (04 §1.6): when their shape changes, ScanVersion must rise so a newer release
// reads every folder again. Raising it: add the new version with the hash this test prints.
var scanShapes = map[int]string{
	1: "0070a0002e93ab2995fc31be",
}

func TestScanVersionFollowsTheDeclaration(t *testing.T) {
	var b strings.Builder
	var walk func(reflect.Type, string)
	walk = func(tp reflect.Type, prefix string) {
		for i := range tp.NumField() {
			f := tp.Field(i)
			fmt.Fprintf(&b, "%s%s %s %q\n", prefix, f.Name, f.Type, f.Tag)
			if f.Type.Kind() == reflect.Struct {
				walk(f.Type, prefix+f.Name+".")
			}
		}
	}
	for _, v := range []any{Decl{}, Fingerprint{}, Origin{}, Kept{}} {
		walk(reflect.TypeOf(v), reflect.TypeOf(v).Name()+".")
	}
	h := sha256.Sum256([]byte(b.String()))
	got := hex.EncodeToString(h[:12])
	if scanShapes[ScanVersion] != got {
		t.Fatalf("what a scan keeps changed shape (%s); raise ScanVersion to %d and add {%d: %q} to scanShapes", got, ScanVersion+1, ScanVersion+1, got)
	}
}

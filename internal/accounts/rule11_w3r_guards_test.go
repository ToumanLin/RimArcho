//go:build windows

package accounts

import (
	"encoding/binary"
	"testing"
)

// 11 §4: session secrets are protected with current-user DPAPI, never machine scope. The
// DPAPI blob records its flags after the version, provider GUID, master-key version and
// master-key GUID (offset 40); CRYPTPROTECT_LOCAL_MACHINE (0x4) must not be among them.
func TestRule11SessionDPAPIIsCurrentUserScope(t *testing.T) {
	blob, err := protect(t.TempDir(), []byte("offline-fixture-session-value"))
	if err != nil {
		t.Fatal(err)
	}
	if len(blob) < 44 {
		t.Fatalf("DPAPI blob too short: %d bytes", len(blob))
	}
	if flags := binary.LittleEndian.Uint32(blob[40:44]); flags&0x4 != 0 {
		t.Fatalf("session protected with machine scope (blob flags %#x)", flags)
	}
}

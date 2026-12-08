//go:build !windows

package app_test

import (
	"crypto/sha256"
	"encoding/hex"
)

// sha256Line is a .sha256 file for b named name.
func sha256Line(b []byte, name string) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]) + "  " + name + "\n"
}

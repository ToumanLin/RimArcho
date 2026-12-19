//go:build !windows

package app

import "os"

// No native Connector on this platform; used by synthetic repair tests.
func replaceSteamFile(dst *os.Root, tmp, name string, c connectorEvent) error {
	if err := dst.Rename(tmp, name); err != nil {
		return err
	}
	return checkSteamContent(dst, name, c)
}

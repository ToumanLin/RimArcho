//go:build !windows && !linux

package netcfg

// Elsewhere (macOS) the environment's proxy variables are the system proxy.
func readSystemProxy() systemProxySettings { return systemProxySettings{} }

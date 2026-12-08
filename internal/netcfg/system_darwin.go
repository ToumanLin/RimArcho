package netcfg

import (
	"context"
	"os/exec"
	"time"
)

// readSystemProxy is the network's proxy as macOS reports it (17 §2.2), through scutil, which
// prints the SystemConfiguration proxy dictionary without cgo. The environment's proxy
// variables come first, in ProxyFor.
func readSystemProxy() systemProxySettings { return macProxy(scutilProxy()) }

// scutilProxy is `scutil --proxy`'s output; "" when it fails.
func scutilProxy() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "/usr/sbin/scutil", "--proxy").Output()
	if err != nil {
		return ""
	}
	return string(b)
}

package app

import (
	"strconv"

	"golang.org/x/sys/windows/registry"
)

// windowsBuild is Windows' CurrentBuildNumber, 0 when it cannot be read (the usage count's
// os, feedback.PingOS).
func windowsBuild() int {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return 0
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("CurrentBuildNumber")
	n, _ := strconv.Atoi(v)
	return n
}

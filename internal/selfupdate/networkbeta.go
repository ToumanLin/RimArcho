package selfupdate

import (
	"regexp"
	"strconv"
	"strings"
)

var networkTag = regexp.MustCompile("^v?[0-9]+[.][0-9]+[.][0-9]+-network[.][1-9][0-9]*$")

func NetworkBuild(v string) bool {
	_, ok := parseVersion(v)
	return ok && networkTag.MatchString(v)
}

// Network builds target the next patch. Only its immediately preceding stable
// release may be offered as a rollback; never roll back a stable installation.
func NetworkBase(v string) string {
	if !NetworkBuild(v) {
		return ""
	}
	ver, _ := parseVersion(v)
	n, err := strconv.Atoi(ver.core[2])
	if err != nil || n < 1 {
		return ""
	}
	ver.core[2] = strconv.Itoa(n - 1)
	return strings.Join(ver.core, ".")
}

func (c *Client) channelRelease(r githubRelease) bool {
	if NetworkBuild(r.Tag) {
		base := NetworkBase(r.Tag)
		return c.NetworkBeta && r.Prerelease && base != "" && !Newer(base, "1.3.3") && c.release(r).Installable() == nil
	}
	if !c.NetworkBeta {
		return true
	}
	v, ok := parseVersion(r.Tag)
	return ok && len(v.pre) == 0 && !r.Prerelease
}

// Only offer a preview when this platform can also install its stable base.
// If the release list rolls past that base, fail closed and prefer stable.
func (c *Client) hasNetworkBase(tag string, releases []githubRelease) bool {
	base := NetworkBase(tag)
	for _, r := range releases {
		if !r.Draft && !r.Prerelease && r.Tag == "v"+base && c.release(r).Installable() == nil {
			return true
		}
	}
	return false
}

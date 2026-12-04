package view

import (
	"regexp"
	"strings"
)

// A background task's failure reason, Can it run's refused resubscribe and a pack that could
// not be put in place, in the interface language (VM round 1.1.9 V3): whole lines, with
// names and paths kept verbatim. Their names and paths hold no "; " or line break, so a
// joined reason ("…; Gone is no longer on disk") is split first and each part translated.
func init() {
	for _, key := range []string{
		"not trashable: %s is a subscribed, loadable mod; unsubscribe it in Steam instead",
		"not trashable: %s is in src:%s; RimArcho only moves copies in registered Mods/, SteamCMD or extra folders, and hidden or unsubscribed workshop folders, to the recycle bin",
		"not trashable: %s is a link %s made to %s, not a folder; RimArcho does not delete other tools' links: remove it in %s, or delete the link itself in its folder (its target stays)",
		"%s is no longer on disk",
		"Steam did not confirm it (%s)",
		"Steam refused to subscribe to %s again",
		"could not move the new pack into %s: another program (often an antivirus or the search indexer) still holds a file in it; try again in a moment",
	} {
		f := interfaceFormatFor(key)
		f.re = regexp.MustCompile(strings.ReplaceAll(f.re.String(), "(.+?)", `([^;
]+?)`))
		interfaceFormats = append(interfaceFormats, f)
	}
}

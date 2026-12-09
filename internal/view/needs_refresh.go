package view

import "github.com/ToumanLin/RimArcho/internal/app"

// RefreshDirectories replaces live filesystem observations without rebuilding findings.
func RefreshDirectories(a *app.App, old *Needs) *Needs {
	defer sayingWordings()()
	n := *old
	n.Items = nil
	for _, it := range old.Items {
		if it.code != directoryCode {
			n.Items = append(n.Items, it)
		}
	}
	for _, it := range directoryNeeds(a) {
		it.Section = SectionOf(it.Group)
		identifyNeed(&it)
		n.Items = append(n.Items, it)
	}
	playersChoice(a, n.Items) // the refreshed items' I (16 §2.4)
	indexNeeds(&n)
	return &n
}

// RebindNeedsLinks gives a detached reader's actions identities registered on the
// receiving App. Only server-owned snapshots cross this boundary, never GUI JSON.
func RebindNeedsLinks(a *app.App, n *Needs, links []*app.GameLink) *Needs {
	defer sayingWordings()()
	for i, it := range n.Items {
		if it.code != codeLinkHealth && it.code != app.CodeLinkRecovery {
			continue
		}
		copy := *n
		copy.Items = append([]Need{}, n.Items[:i]...)
		for _, fresh := range linkNeeds(a, links) {
			fresh.Section = SectionOf(fresh.Group)
			identifyNeed(&fresh)
			copy.Items = append(copy.Items, fresh)
		}
		copy.Items = append(copy.Items, n.Items[i+1:]...)
		playersChoice(a, copy.Items) // the rebound items' I (16 §2.4)
		indexNeeds(&copy)
		return &copy
	}
	return n
}

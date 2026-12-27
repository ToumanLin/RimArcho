package cmds

import (
	"errors"
	"fmt"
	"net/url"

	"github.com/ToumanLin/RimArcho/internal/render"
)

// The daily usage count's install ID (16 §2.14 "Usage count"): show it, reset it, ask the
// feedback relay what it holds under it, or have the relay delete it. Settings' "reset my
// ID", "what the relay holds" and "delete my data" run these.
func init() {
	register(&Command{Name: "usage", Summary: "the daily usage count: its setting, this install's random ID and the last day sent", MaxArgs: 0, Run: usageCmd})
	register(&Command{Name: "usage reset-id", Summary: "give this install a new random ID for the usage count (what the relay holds under the old one is no longer linked to it)", MaxArgs: 0, Run: usageResetCmd})
	register(&Command{Name: "usage held", Summary: "ask the feedback relay what it holds under this install's ID", MaxArgs: 0, Run: usageHeldCmd})
	register(&Command{Name: "usage forget", Summary: "have the feedback relay delete everything it holds under this install's ID, then take a new ID", MaxArgs: 0, Run: usageForgetCmd})
}

func usageCmd(c *Ctx, a *Args) (*render.Doc, error) {
	d, root := render.New("usage count")
	root.KV("usage.ping", Setting(c.App, "usage.ping"))
	root.KV("id", c.App.UsageID())
	last := c.App.UsagePingState().Last
	if last == "" {
		last = "not sent yet"
	}
	root.KV("last sent", last)
	return d, nil
}

func usageResetCmd(c *Ctx, a *Args) (*render.Doc, error) {
	id, err := c.App.ResetUsageID()
	if err != nil {
		return nil, err
	}
	d, _ := render.New(fmt.Sprintf("new ID %s; what the relay holds under the old one is no longer linked to this install and expires on its own", id))
	return d, nil
}

func usageHeldCmd(c *Ctx, a *Args) (*render.Doc, error) {
	h, err := c.App.UsageHeld(c.Context)
	if err != nil {
		return nil, relayAskErr(err)
	}
	if h.Days == 0 && h.Facts == 0 && len(h.ConnectionTests) == 0 {
		d, _ := render.New("the relay holds nothing under this install's ID")
		return d, nil
	}
	d, root := render.New(fmt.Sprintf("the relay holds %d daily counts (%s to %s) and %d shared Mod facts under this install's ID; it keeps them %d days", h.Days, h.First, h.Last, h.Facts, h.Retention))
	if len(h.ConnectionTests) > 0 {
		d, root = render.New(fmt.Sprintf("the relay holds %d daily counts, %d shared Mod facts and %d connection tests under this install's ID", h.Days, h.Facts, len(h.ConnectionTests)))
		for _, r := range h.ConnectionTests {
			root.Add("connection test: " + r)
		}
	}
	for _, r := range h.Rows {
		root.Add(r)
	}
	return d, nil
}

func usageForgetCmd(c *Ctx, a *Args) (*render.Doc, error) {
	n, err := c.App.ForgetUsageData(c.Context)
	if err != nil {
		return nil, relayAskErr(err)
	}
	d, _ := render.New(fmt.Sprintf("the relay deleted %d records under this install's ID; this install has a new ID", n))
	return d, nil
}

// relayAskErr says why the relay could not be asked: a connection that never reached it in
// words, with only the transport's cause (no request line) in parentheses; an answer it gave
// or a missing relay as they are.
func relayAskErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("could not reach the feedback relay (%s); try again later", ue.Err)
	}
	return fmt.Errorf("could not ask the feedback relay: %w", err)
}

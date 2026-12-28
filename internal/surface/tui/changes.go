package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// updates (16 §2.9, §9.1): three simple lists. 1 the sources (enter checks one, K every
// one with mods); 2 the updates waiting for the player (u updates one, U every one shown —
// the dry run first, then a background task, refused while a game runs; Del removes the
// subscription; p backs up this version first; ctrl+w opens the source page); 3 the change
// history: one row per mod with what its changes mean, by tier — the current plan's mods
// since that plan was last played (a: the whole library); new and gone mods are one summary
// row; older changes follow by day. enter expands a row (the grouped summary, then every
// fact), i shows its raw file list. ctrl+w opens the Workshop change notes, ctrl+o the
// folder, S sorts, D goes to Can it run for dependencies, p backs up this version (twice: it
// copies files), Del removes a subscription RimArcho keeps. + (or a paste) goes to add a subscription;
// tab / shift+tab go to the other pages of Mod library.

const (
	chHead    = iota + 1 // a heading
	chDim                // detail text
	chMod                // a mod's row
	chGroup              // new and gone (expands)
	chDay                // an older day (expands)
	chSource             // a subscription source (enter checks it)
	chPending            // an update waiting for the player
	chGone               // an installed copy removed from the Workshop
	chScope              // already updated's scope: what is shown, since when, the key that switches
)

type chRow struct {
	text string
	kind int
	mod  *modchanges.Row
	src  *view.SubscriptionSource
	pend *view.PendingUpdate
	gone *view.RemovedSubscription
	key  string // what enter expands; the row's identity across reloads
}

type chState struct {
	rows          []chRow
	cursor, off   int
	page          *modchanges.Page
	subscriptions *view.SubscriptionsPage
	open          map[string]bool     // expanded rows, days and groups
	raw           map[string][]string // raw file lists shown (i)
	library       bool                // the whole library (a)
	of, ofName    string              // only this mod's Lineage (C); "" every mod
}

func rowKey(r *modchanges.Row) string { return fmt.Sprintf("%s|%d|%d", r.ID, r.Before, r.After) }

func (m *model) loadChanges() {
	c := &m.chg
	if c.open == nil {
		c.open, c.raw = map[string]bool{}, map[string][]string{}
	}
	key := c.cursorKey() // the cursor stays on its row when the page is read again
	c.rows, c.page = nil, nil
	if m.st == nil {
		return
	}
	o := modchanges.Opts{Library: c.library}
	if c.of != "" {
		o.Of, o.OfName = view.LineageIDs(m.st.Ix, c.of), c.ofName
	}
	p, err := view.BuildSubscriptions(m.app, m.st, o)
	if err != nil {
		c.rows = append(c.rows, chRow{text: view.ErrorText(err.Error()), kind: chDim})
		return
	}
	c.page, c.subscriptions = p.History, p
	c.relayoutAt(key)
}

// build lays the page out as rows.
func (c *chState) build() {
	p := c.page
	add := func(text string, kind int) { c.rows = append(c.rows, chRow{text: text, kind: kind}) }
	if c.subscriptions != nil {
		add("1 "+T("sources"), chHead)
		// the sources as a table: names, then their counts right-aligned (16 §7.3 rule 9)
		nameW, countW := 0, 0
		for _, s := range c.subscriptions.Sources {
			nameW, countW = max(nameW, width.StringWidth(s.Name)), max(countW, len(itoa(s.Count)))
		}
		for i := range c.subscriptions.Sources {
			s := &c.subscriptions.Sources[i]
			text := strings.TrimRight(fmt.Sprintf("  %s  %*d  %s  %s  %s", fit(s.Name, nameW), countW, s.Count, s.Checked, s.Result, s.Account), " ")
			c.rows = append(c.rows, chRow{text: text, kind: chSource, src: s, key: "src:" + s.Key})
			for _, failure := range s.Failures {
				for _, item := range failure.Items {
					add("    "+item, chDim)
				}
			}
		}
		add("", chDim)
		add("2 "+T("Waiting for you to update"), chHead) // the window's names (16 §2.9)
		for i := range c.subscriptions.Pending {
			r := &c.subscriptions.Pending[i]
			c.rows = append(c.rows, chRow{text: "  " + r.Name + "  " + r.Source + "  " + r.Installed + " → " + r.Available + "  " + strings.Join(r.UsedIn, ", "), kind: chPending, pend: r, key: "pend:" + r.ID})
		}
		if len(c.subscriptions.Pending) == 0 {
			add("  "+T("No known updates. Check a source above."), chDim)
		}
	}
	if c.subscriptions != nil {
		heading := false
		for i := range c.subscriptions.Gone {
			r := &c.subscriptions.Gone[i]
			if c.of != "" && c.of != r.ID || c.of == "" && !c.library && !r.InPlan {
				continue
			}
			if !heading {
				add("", chDim)
				add("  "+T("Won't update any more"), chHead)
				heading = true
			}
			k := "gone:" + r.ID
			c.rows = append(c.rows, chRow{text: "  " + r.Name + "  " + T("removed from the Workshop"), kind: chGone, gone: r, key: k})
			if c.open[k] {
				add("    "+T("The author deleted the Workshop page or made it private; your installed copy still works, but Steam will never update it."), chDim)
				add("    "+T("After unsubscribing, it cannot be downloaded again. To keep it, back up this version first."), chDim)
			}
		}
	}
	if len(c.rows) > 0 {
		add("", chDim)
	}
	add("3 "+T("Already updated"), chHead)
	// the window's scope bar: what is shown and since when, then the key that switches;
	// "\x00" parts are drawn as a key and its label (changeLines)
	switch {
	case c.of != "":
		add("  "+Tf("Only %s", c.ofName)+"  "+T("esc shows every mod"), chScope)
	case c.library:
		add("  "+T("every mod")+"  "+p.Since+"\x00a\x00"+Tf("list “%s”", p.Plan), chScope)
	default:
		add("  "+Tf("list “%s”", p.Plan)+"  "+p.Since+"\x00a\x00"+T("every mod"), chScope)
	}
	if p.NoScan {
		add("  "+T("No scan yet (R scans)"), chDim)
		return
	}
	c.tiered(p.Rows, "  ")
	c.group(p.Arrivals, "now", "  ")
	if len(p.Rows) == 0 && p.Arrivals == nil && c.of == "" {
		add("  "+T("nothing changed"), chDim)
	}
	if len(p.Older) > 0 && c.of == "" {
		add("", chDim)
		add("  "+T("earlier"), chHead)
	}
	for _, d := range p.Older {
		k := "day:" + d.Day
		n := len(d.Rows)
		if d.Arrivals != nil {
			n += len(d.Arrivals.Rows)
		}
		open := c.of != "" || c.open[k]
		mark := "▸ "
		if open {
			mark = "▾ "
		}
		c.rows = append(c.rows, chRow{text: "  " + mark + d.Day + "  " + Tf("%d mods", n), kind: chDay, key: k})
		if open {
			c.tiered(d.Rows, "    ")
			c.group(d.Arrivals, d.Day, "    ")
		}
	}
}

// tiered lists rows under their tier's heading.
func (c *chState) tiered(rs []modchanges.Row, ind string) {
	tier := 0
	for i := range rs {
		r := &rs[i]
		if r.Tier != tier {
			tier = r.Tier
			c.rows = append(c.rows, chRow{text: ind + r.TierText, kind: chHead})
		}
		c.mod(r, ind+"  ")
	}
}

func (c *chState) mod(r *modchanges.Row, ind string) {
	k := rowKey(r)
	c.rows = append(c.rows, chRow{text: ind + r.Mod + "  " + r.Text, kind: chMod, mod: r, key: k})
	if c.open[k] {
		for _, d := range r.Details {
			c.rows = append(c.rows, chRow{text: ind + "    " + d, kind: chDim})
		}
		if r.HasFiles() {
			if fs, ok := c.raw[k]; ok {
				for _, f := range fs {
					c.rows = append(c.rows, chRow{text: ind + "      " + f, kind: chDim})
				}
			} else {
				c.rows = append(c.rows, chRow{text: ind + "    " + T("i shows the files"), kind: chDim})
			}
		}
	}
}

// group is the one row of new and gone mods; enter lists them.
func (c *chState) group(g *modchanges.Group, where, ind string) {
	if g == nil {
		return
	}
	k := "group:" + where
	mark := "▸ "
	if c.open[k] {
		mark = "▾ "
	}
	c.rows = append(c.rows, chRow{text: ind + mark + g.Text, kind: chGroup, key: k})
	if c.open[k] {
		for i := range g.Rows {
			c.mod(&g.Rows[i], ind+"  ")
		}
	}
}

// selectable rows are the sources, the updates, the mods, the groups and the days.
func (r chRow) selectable() bool {
	return r.kind == chMod || r.kind == chGroup || r.kind == chDay || r.kind == chSource || r.kind == chPending || r.kind == chGone
}

// home puts the cursor where the page starts: the first update waiting, else the first
// change (the sources are above, reached with 1 or ↑).
func (c *chState) home() {
	for i, r := range c.rows {
		if r.selectable() && r.kind != chSource {
			c.cursor = i
			return
		}
	}
	c.cursor = 0
	if c.cursor < len(c.rows) && !c.rows[c.cursor].selectable() {
		c.moveCursor(1)
	}
}

func (c *chState) moveCursor(d int) {
	for i := c.cursor + d; i >= 0 && i < len(c.rows); i += d {
		if c.rows[i].selectable() {
			c.cursor = i
			return
		}
	}
	if c.cursor < len(c.rows) && !c.rows[c.cursor].selectable() && d > 0 {
		c.moveCursor(-1)
	}
}

// cursorKey is the identity of the cursor's row ("" a heading or nothing).
func (c *chState) cursorKey() string {
	if c.cursor < len(c.rows) {
		return c.rows[c.cursor].key
	}
	return ""
}

// relayout rebuilds the rows and keeps the cursor on the same row.
func (c *chState) relayout() { c.relayoutAt(c.cursorKey()) }

// relayoutAt rebuilds the rows with the cursor on the row of key ("" where the page starts).
func (c *chState) relayoutAt(key string) {
	c.rows = nil
	if c.page != nil {
		c.build()
	}
	for i, r := range c.rows {
		if key != "" && r.key == key {
			c.cursor = i
			return
		}
	}
	if key == "" {
		c.home()
		return
	}
	c.cursor = min(c.cursor, max(len(c.rows)-1, 0))
	if c.cursor < len(c.rows) && !c.rows[c.cursor].selectable() {
		c.moveCursor(1)
	}
}

func (m *model) changesKey(s string) tea.Cmd {
	c := &m.chg
	var r *chRow
	if c.cursor < len(c.rows) && c.rows[c.cursor].selectable() {
		r = &c.rows[c.cursor]
	}
	var mod *modchanges.Row
	var pend *view.PendingUpdate
	if r != nil {
		mod, pend = r.mod, r.pend
	}
	if cmd, done := m.changesRowKey(s, r, mod, pend); done {
		return cmd
	}
	return m.changesListKey(s, r, mod)
}

// armLock arms p to back up this version of the mod ref. The armed line starts with what
// the list does (16 §2.9); prompt follows it with the name last, which a narrow terminal
// may cut, and on a change row says it is the updated version.
func (m *model) armLock(ref, prompt, name string) tea.Cmd {
	note, err := view.PinNoteFor(m.app, ref)
	if err != nil {
		m.say(sayFail, m.humanize(err.Error()))
		return nil
	}
	return m.arm("p", note+"  "+Tf(prompt, name), func(m *model) tea.Cmd {
		m.act(Tf("Backed up %s", name), "pin", ref)
		m.reload()
		m.loadChanges()
		return nil
	})
}

// changesRowKey handles the Changes keys that act on subscriptions, sources, a gone
// copy or a pending update; done is false when s is left to changesListKey.
func (m *model) changesRowKey(s string, r *chRow, mod *modchanges.Row, pend *view.PendingUpdate) (cmd tea.Cmd, done bool) {
	c := &m.chg
	switch s {
	case "+":
		return m.openAdd(""), true
	case "K":
		return m.checkSources(c.allSources()), true
	case "U":
		if c.subscriptions != nil {
			return m.updatePending(c.shownPending(), true), true
		}
		return nil, true
	case "u":
		if pend != nil {
			return m.updatePending([]view.PendingUpdate{*pend}, false), true
		}
		return nil, true
	case "delete":
		switch {
		case pend != nil && pend.Kind != app.LibWorkshop:
			return m.removeSubscription(pend.Ref, pend.Name), true
		case mod != nil && m.subscriptionOf(mod.ID):
			return m.removeSubscription(mod.Ref, mod.Mod), true
		}
		m.say(sayInfo, T("Not a RimArcho subscription. Steam subscriptions are removed in the mod library."))
		return nil, true
	}
	if r != nil && r.kind == chSource && s == "enter" {
		return m.checkSources([]string{r.src.Key}), true
	}
	if r != nil && r.gone != nil {
		g := r.gone
		if s == "l" {
			return m.openLibraryInstance(g.ID), true
		}
		if s == "p" {
			return m.armLock(g.Ref, "p again: back up %s", g.Name), true
		}
	}
	if s == "l" {
		if pend != nil {
			return m.openLibraryInstance(pend.ID), true
		}
		if mod != nil && mod.Present {
			return m.openLibraryInstance(mod.ID), true
		}
	}
	if pend != nil {
		switch s {
		case "p":
			return m.armLock(pend.Ref, "p again: back up %s", pend.Name), true
		case "ctrl+w":
			return m.openSource(pend), true
		}
	}
	return nil, false
}

// changesListKey handles the Changes keys that move, open or act on the row's mod.
func (m *model) changesListKey(s string, r *chRow, mod *modchanges.Row) tea.Cmd {
	c := &m.chg
	page := max(m.h-bodyTop-2, 1)
	switch s {
	case "1", "2", "3":
		for i, row := range c.rows {
			if len(row.text) > 1 && row.text[:2] == s+" " {
				c.cursor, c.off = i, i
				break
			}
		}
	case "down", "j":
		c.moveCursor(1)
	case "up", "k":
		c.moveCursor(-1)
	case "pgdown":
		for i := 0; i < page; i++ {
			c.moveCursor(1)
		}
	case "pgup":
		for i := 0; i < page; i++ {
			c.moveCursor(-1)
		}
	case "enter":
		if r != nil {
			c.open[r.key] = !c.open[r.key]
			c.relayout()
		}
	case "i":
		if mod != nil && mod.HasFiles() {
			k := r.key
			if _, ok := c.raw[k]; ok {
				delete(c.raw, k)
			} else {
				c.raw[k], c.open[k] = view.ChangeFiles(m.app, mod.Before, mod.After), true
			}
			c.relayout()
		}
	case "a":
		if c.of == "" {
			c.library = !c.library
			c.cursor, c.off = 0, 0
			c.rows = nil // the cursor goes home, not to the row it was on
			m.loadChanges()
			c.home()
		}
	case "tab":
		return m.openAdd("")
	case "shift+tab":
		return m.openLibrary()
	case "ctrl+o":
		if mod != nil {
			return m.openFolderOf(mod.ID)
		}
	case "ctrl+w":
		if mod != nil {
			return m.openChangeNotes(mod.WorkshopID)
		}
	case "S":
		if has(mod, modchanges.ActSort) {
			return m.listAction(view.ListSort)
		}
	case "D":
		if has(mod, modchanges.ActDeps) {
			m.tab = tabProblems
			return m.ensureProblems()
		}
	case "p":
		if has(mod, modchanges.ActLock) {
			return m.armLock(mod.Ref, "p again: back up %s (updated)", mod.Mod)
		}
	}
	return nil
}

// has: the row offers the action.
func has(r *modchanges.Row, kind string) bool {
	if r == nil {
		return false
	}
	for _, a := range r.Actions {
		if a.Kind == kind {
			return true
		}
	}
	return false
}

// openChangeNotes opens a Workshop item's change notes.
func (m *model) openChangeNotes(ws string) tea.Cmd {
	if !view.IsNumber(ws) {
		m.say(sayInfo, T("No Workshop ID: not a Workshop mod"))
		return nil
	}
	open := m.opts.OpenURL
	if open == nil {
		open = openURL
	}
	if err := open(view.ChangeNotesURL(ws)); err != nil {
		m.say(sayFail, err.Error())
	} else {
		m.say(sayOK, T("Opened the change notes"))
	}
	return nil
}

func (m *model) changeLines(n int) []string {
	c := &m.chg
	page := max(n, 1)
	if c.cursor < c.off {
		c.off = max(c.cursor-1, 0)
	}
	if c.cursor >= c.off+page {
		c.off = c.cursor - page + 1
	}
	var out []string
	for i := c.off; i < len(c.rows) && len(out) < n; i++ {
		r := c.rows[i]
		l := fit(r.text, m.w)
		switch {
		case i == c.cursor && r.selectable():
			l = sSel.Render(l)
		case r.kind == chHead && len(r.text) > 1 && r.text[0] >= '1' && r.text[0] <= '9' && r.text[1] == ' ':
			l = areaHead(r.text[:1], r.text[2:], "", false, m.w) // an area: its key in the slot (16 §7)
		case r.kind == chHead:
			l = sHead.Render(l)
		case r.kind == chScope:
			l = scopeLine(r.text, m.w)
		case r.kind == chDim:
			l = sDimS.Render(l)
		}
		out = append(out, l)
	}
	return out
}

// scopeLine draws already updated's scope: "what  since" secondary, then the key bold and
// what it switches to, 3 cells after (the text's "\x00" parts).
func scopeLine(text string, w int) string {
	parts := strings.Split(text, "\x00")
	if len(parts) != 3 {
		return sSecond.Render(fit(text, w))
	}
	lw := width.StringWidth(parts[0])
	kw := width.StringWidth(parts[1]) + 1 + width.StringWidth(parts[2])
	if lw+3+kw > w {
		return sSecond.Render(fit(parts[0], w))
	}
	return sSecond.Render(parts[0]) + "   " + sBold.Render(parts[1]) + " " + sSecond.Render(parts[2]) + strings.Repeat(" ", w-lw-3-kw)
}

// shownPending: the updates the list shows (U updates all of them).
func (c *chState) shownPending() []view.PendingUpdate {
	var out []view.PendingUpdate
	for _, r := range c.rows {
		if r.pend != nil {
			out = append(out, *r.pend)
		}
	}
	return out
}

// changesPairs: the hint line of updates — what the cursor's row can do, then the page's
// own keys (16 §2.9 keys).
func (m *model) changesPairs() [][2]string {
	c := &m.chg
	var r *chRow
	if c.cursor < len(c.rows) && c.rows[c.cursor].selectable() {
		r = &c.rows[c.cursor]
	}
	var pairs, later [][2]string // the row's main keys, the page's, then the row's others
	switch {
	case r == nil:
	case r.kind == chSource:
		pairs = append(pairs, [2]string{"enter", T("Check this source")})
	case r.kind == chGone:
		pairs = append(pairs, [2]string{"enter", T("Open")}, [2]string{"p", T("Backup this version")}, [2]string{"l", T("Show in the mod library")})
	case r.kind == chPending:
		later = append(later, [2]string{"l", T("Show in the mod library")})
		pairs = append(pairs, [2]string{"u", T("Update subscription")})
		if r.pend.Kind != app.LibWorkshop {
			pairs = append(pairs, [2]string{"Del", T("Remove subscription")})
		}
		later = append(later, [2]string{"p", T("Backup this version first")})
		if r.pend.Opens != "" {
			later = append(later, [2]string{"ctrl+w", T("Open the source page")})
		}
	case r.kind == chMod:
		if r.mod.Present {
			later = append(later, [2]string{"l", T("Show in the mod library")})
		}
		pairs = append(pairs, [2]string{"enter", T("Open")})
		if r.mod.HasFiles() {
			pairs = append(pairs, [2]string{"i", T("files")})
		}
		for _, a := range r.mod.Actions {
			pairs = append(pairs, [2]string{a.Key, a.Label})
		}
	default:
		pairs = append(pairs, [2]string{"enter", T("Open")})
	}
	if len(c.shownPending()) > 1 {
		pairs = append(pairs, [2]string{"U", T("Update all")})
	}
	pairs = append(append(pairs, [2]string{"K", T("Check for updates")}, [2]string{"+", T("Add a subscription")}), later...)
	switch {
	case c.of != "":
		pairs = append(pairs, [2]string{"esc", T("every mod")})
	case c.library:
		pairs = append(pairs, [2]string{"a", T("the current plan")}, [2]string{"esc", T("Back")})
	default:
		pairs = append(pairs, [2]string{"a", T("every mod")}, [2]string{"esc", T("Back")})
	}
	return pairs
}

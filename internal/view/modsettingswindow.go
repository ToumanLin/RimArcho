package view

import (
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// The game's settings window as the Mod settings page shows it (16 §2.9 "The game's
// window"): Archo Monitor's record of the window (19 §2) laid out as the game drew it, in
// rows and columns, with each control's value taken from the settings file where Monitor
// found the setting behind it.

// SettingsWindowView is a settings window as Archo Monitor saw it.
type SettingsWindowView struct {
	Seen string `json:"seen"` // the date it was seen
	Full bool   `json:"full"` // false: the window drew more than Monitor keeps
	// Older: the file differs from the file as the window was recorded (a value changed in
	// that opening or here; app.ModSettingsFile.WindowOutdated), so values of controls
	// without a setting behind them may be out of date.
	Older bool `json:"older"`
	// Build: the Mod's code is another build now, by an update or for another game version (app.ModSettingsFile.WindowOld); a note by the date.
	Build bool `json:"build,omitempty"`
	// Controls is everything the window drew, in drawing order.
	Controls []WindowRow `json:"controls"`
	// Layout is the window's rows and columns; nil when the record has no places (Archo
	// Monitor before 0.14.0), and the controls are then a plain list.
	Layout *WindowBlock `json:"layout,omitempty"`
	// Editable counts the controls that change here; Fixed those that change only in the game.
	Editable int `json:"editable"`
	Fixed    int `json:"fixed"`
}

// WindowRow is one thing the window drew: a heading or text (Kind label), a button, a tab,
// or a control with its value.
type WindowRow struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Text  string `json:"text"` // the value as words: on/off, a number, quoted text
	// Value is the value as stored (True/False, a number, text); Min and Max a slider's range;
	// Pos (and End, for a range) where the value is in it, 0 to 1.
	Value string  `json:"value,omitempty"`
	Min   string  `json:"min,omitempty"`
	Max   string  `json:"max,omitempty"`
	Pos   float64 `json:"pos,omitempty"`
	End   float64 `json:"end,omitempty"`
	// Note is a second text the game drew in the label's place (a slider's "100%").
	Note string `json:"note,omitempty"`
	Tip  string `json:"tip,omitempty"`
	Font string `json:"font,omitempty"` // a label: m a heading, t small
	Dim  bool   `json:"dim,omitempty"`
	// LabelTop: the label is drawn above the control, not left of it; LabelW the label's
	// share of the width when it is left of it, in percent (0: the control decides).
	LabelTop bool    `json:"labelTop,omitempty"`
	LabelW   float64 `json:"labelW,omitempty"`
	// BoxFirst: a checkbox the game draws left of its text.
	BoxFirst bool `json:"boxFirst,omitempty"`
	// Edit is how the value changes here (bool, integer, number, text); "" only in the game.
	// Name is the key the settings file stores it under, Stored whether the file stores it
	// now, Old the stored text ("" when not stored), Default the Mod's default when known.
	Edit    string `json:"edit,omitempty"`
	Name    string `json:"name,omitempty"`
	Stored  bool   `json:"stored,omitempty"`
	Old     string `json:"old,omitempty"`
	Default string `json:"default,omitempty"`
	// Secret: a key, token or password, covered until the player asks (SettingRow.Secret).
	Secret bool `json:"secret,omitempty"`
}

// WindowBlock is a part of the window's layout: rows stacked, columns side by side, or one
// control (Row) or separator (Line).
type WindowBlock struct {
	Dir string `json:"dir,omitempty"` // rows, cols; "" a leaf
	// Box: section (rows inside a frame), tabs (columns that are the window's tabs).
	Box string `json:"box,omitempty"`
	// X is the space before the block and W its width, in percent of its parent's width: X
	// from the parent's left edge in rows, from the block before it in columns.
	X float64 `json:"x"`
	W float64 `json:"w"`
	// Gap is the space above the block in rows, in the game's pixels.
	Gap   int            `json:"gap,omitempty"`
	Items []*WindowBlock `json:"items,omitempty"`
	Row   *WindowRow     `json:"row,omitempty"`
	Line  bool           `json:"line,omitempty"`
}

// windowView makes f's recorded window: sc is what the file stores now (nil: no file, or
// unreadable), older whether the file changed since the record.
func windowView(f *app.ModSettingsFile, sc *app.SettingsContent, older bool) *SettingsWindowView {
	w := f.Window
	v := &SettingsWindowView{Seen: LongDate(w.Seen), Full: w.Full, Older: older, Build: f.WindowOld, Controls: make([]WindowRow, len(w.Controls))}
	stored := map[string]*app.SettingValue{}
	if sc != nil {
		for i := range sc.Values {
			stored[sc.Values[i].Key] = &sc.Values[i]
		}
	}
	for i := range w.Controls {
		v.Controls[i] = windowRow(&w.Controls[i], sc, stored, older)
		if app.SecretControl(w.Controls, i, v.Controls[i].Name) {
			v.Controls[i].Text, v.Controls[i].Secret = SecretText, true
		}
		switch r := &v.Controls[i]; {
		case r.Edit != "":
			v.Editable++
		case r.Kind != "label" && r.Kind != "button" && r.Kind != "tab":
			v.Fixed++
		}
	}
	v.Layout = windowLayout(&w.SettingsWindow, v.Controls)
	return v
}

// windowRow is control c as shown: its value is the file's when the file stores the setting
// behind it, else the recorded one (the Mod's default when the file changed since and the
// default is known).
func windowRow(c *logs.SettingsControl, sc *app.SettingsContent, stored map[string]*app.SettingValue, older bool) WindowRow {
	r := WindowRow{Kind: c.Kind, Label: c.Label, Value: c.Value, Min: c.Min, Max: c.Max, Tip: c.Tip, Font: c.Font, Dim: c.Dim, Note: c.Note}
	ed := app.WindowEditor(c)
	if sc != nil && ed.Kind != "" {
		key, sv := c.Key, (*app.SettingValue)(nil)
		if key != "" {
			sv = stored[key]
		} else {
			// ExposeData did not name the key: the field's own name, when the file stores it
			for k, v := range stored {
				if strings.EqualFold(k, c.Field) {
					key, sv = k, v
				}
			}
		}
		switch {
		case sv != nil && windowKindFits(c.Type, sv.Kind):
			r.Edit, r.Name, r.Stored, r.Old, r.Value = ed.Kind, key, true, sv.Value, sv.Value
		case sv == nil && c.Key != "":
			r.Edit, r.Name = ed.Kind, key
			if older && c.Default != "" {
				r.Value = c.Default // not stored any more: the Mod uses its default
			}
		}
		r.Default = c.Default
	}
	if r.Value != c.Value {
		r.Label = relabel(r.Label, c.Value, r.Value)
		r.Note = "" // it said the recorded value
	}
	c2 := *c
	c2.Value = r.Value
	r.Text = WindowText(c2)
	switch c.Kind {
	case "slider":
		r.Pos = sliderPos(r.Value, c.Min, c.Max)
	case "range":
		if a, b, ok := strings.Cut(r.Value, "~"); ok {
			r.Pos, r.End = sliderPos(a, c.Min, c.Max), sliderPos(b, c.Min, c.Max)
		}
	}
	return r
}

// windowKindFits: a stored value of kind (app.SettingValue.Kind) can be a field of typ.
func windowKindFits(typ, kind string) bool {
	switch typ {
	case "bool":
		return kind == "bool"
	case "int", "float":
		return kind == "number"
	case "string":
		// a text that reads as a number or on/off is still the field's text
		return kind == "text" || kind == "number" || kind == "bool"
	}
	return false
}

func sliderPos(v, lo, hi string) float64 {
	x, err1 := strconv.ParseFloat(v, 64)
	a, err2 := strconv.ParseFloat(lo, 64)
	b, err3 := strconv.ParseFloat(hi, 64)
	if err1 != nil || err2 != nil || err3 != nil || b <= a {
		return 0
	}
	p := (x - a) / (b - a)
	return max(0, min(1, p))
}

// relabel puts a control's new value into a label that showed the old one ("Range: 20"),
// when the old value stands there as a number of its own.
func relabel(label, old, now string) string {
	if old == "" || now == "" || !isNumberText(old) {
		return label
	}
	at := -1
	for i := 0; i+len(old) <= len(label); i++ {
		if label[i:i+len(old)] != old {
			continue
		}
		before, after := rune(' '), rune(' ')
		if i > 0 {
			before = rune(label[i-1])
		}
		if i+len(old) < len(label) {
			after = rune(label[i+len(old)])
		}
		if unicode.IsDigit(before) || before == '.' || unicode.IsDigit(after) || after == '.' && i+len(old)+1 < len(label) && unicode.IsDigit(rune(label[i+len(old)+1])) {
			continue
		}
		at = i
	}
	if at < 0 {
		return label
	}
	return label[:at] + now + label[at+len(old):]
}

func isNumberText(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

// ---- layout ----

// wnode is a rect of the window while it is laid out: a control, a separator or a frame.
type wnode struct {
	x0, y0, x1, y1 int
	order          int
	row            *WindowRow
	line           bool
	box            string // section, scroll: a container of kids
	kids           []*wnode
	in             int // the record's scroll box it was drawn in (1-based), 0 none
}

// cutSlack is how far two rects may overlap and still be apart (the game's tabs overlap the
// frame under them by a pixel).
const cutSlack = 2

// rowOverlap is how far a line may reach into the next one when nothing else separates them.
const rowOverlap = 8

func rectOK(r []int) bool { return len(r) == 4 && r[2] >= 0 && r[3] >= 0 }

// windowLayout turns the record's rects into rows and columns: nil when a control has no
// rect (a record from Archo Monitor before 0.14.0) or nothing was drawn.
func windowLayout(w *logs.SettingsWindow, rows []WindowRow) *WindowBlock {
	if len(w.Controls) == 0 {
		return nil
	}
	for i := range w.Controls {
		if !rectOK(w.Controls[i].R) {
			return nil
		}
	}
	nodes := tabNodes(controlNodes(w, rows))
	// the record's boxes: separators are leaves, sections and scroll views hold what is in them
	boxes := make([]*wnode, len(w.Boxes))
	for i, b := range w.Boxes {
		if !rectOK(b.R) {
			continue
		}
		n := &wnode{x0: b.R[0], y0: b.R[1], x1: b.R[0] + b.R[2], y1: b.R[1] + b.R[3], order: len(w.Controls) + i, in: b.In}
		switch b.Kind {
		case "line":
			n.line = true
			nodes = append(nodes, n)
		case "section", "scroll":
			n.box = b.Kind
			boxes[i] = n
		}
	}
	if len(w.Size) == 2 {
		pullLines(nodes, w.Size[0])
		foldColumns(nodes, w.Size[0])
	}
	endAtContent(nodes, boxes)
	fitAligned(w, nodes)
	endLabels(nodes)
	endLines(nodes, boxes)
	var top []*wnode
	for _, n := range nodes {
		top = placeNode(n, boxes, top)
	}
	for _, b := range boxes {
		if b != nil {
			top = placeNode(b, boxes, top)
		}
	}
	x0, x1 := 0, 0
	if len(w.Size) == 2 {
		x1 = w.Size[0]
	}
	for _, n := range top {
		x0, x1 = min(x0, n.x0), max(x1, n.x1)
	}
	if len(top) == 0 || x1 <= x0 {
		return nil
	}
	root := layoutNodes(top, x0, x1)
	root.X, root.W = 0, 100
	return root
}

// pullLines moves a scroll view's lines recorded far outside the window back to where its
// first line starts: some lists' recorded place moves right by the view's width on each line
// (Cherry Picker), and as columns they would be a letter wide.
func pullLines(nodes []*wnode, width int) {
	byBox := map[int][]*wnode{}
	for _, n := range nodes {
		if n.in > 0 {
			byBox[n.in] = append(byBox[n.in], n)
		}
	}
	for _, ns := range byBox {
		x0, x1 := bounds(ns)
		if x1-x0 <= 2*width {
			continue
		}
		for _, line := range splitNodes(ns, true) {
			if lx, _ := bounds(line); lx-x0 >= width/2 {
				for _, n := range line {
					n.x0, n.x1 = n.x0-lx+x0, n.x1-lx+x0
				}
			}
		}
	}
}

// foldColumns puts what was drawn right of the window under the rest: a list that ran out of
// height went on in a column the player never sees (More Pause Events). Its settings can be
// changed here, and as columns they would halve the ones the window shows.
func foldColumns(nodes []*wnode, width int) {
	var in, out []*wnode
	for _, n := range nodes {
		switch {
		case n.in != 0:
		case n.x0 >= width:
			out = append(out, n)
		default:
			in = append(in, n)
		}
	}
	if len(in) == 0 || len(out) == 0 {
		return
	}
	x0, _ := bounds(in)
	_, bottom := boundsY(in)
	for _, col := range splitNodes(out, false) {
		cx, _ := bounds(col)
		cy, cb := boundsY(col)
		for _, n := range col {
			n.x0, n.x1, n.y0, n.y1 = n.x0-cx+x0, n.x1-cx+x0, n.y0-cy+bottom, n.y1-cy+bottom
		}
		bottom += cb - cy
	}
}

// fitAligned gives a centred or right-aligned text that shares its rect with something else the
// place its words take: "[Expand]" at the right end of a heading's line, or the ends and value a
// Mod writes over one slider ("0 … 50% … 1", all with the slider's width).
func fitAligned(w *logs.SettingsWindow, nodes []*wnode) {
	type fit struct {
		n      *wnode
		x0, x1 int
	}
	var fits []fit
	for _, n := range nodes {
		if n.row == nil || n.row.Kind != "label" || n.order >= len(w.Controls) {
			continue
		}
		c := &w.Controls[n.order]
		free := n.x1 - n.x0 - textWidth(c.Label, c.Font)
		if c.Align == "" || free <= 0 {
			continue
		}
		for _, o := range nodes {
			if o == n || o.line || o.in != n.in || o.x0 >= n.x1 || o.x1 <= n.x0 {
				continue
			}
			if oy, cy := (o.y0+o.y1)/2, (n.y0+n.y1)/2; oy > n.y0 && oy < n.y1 && cy > o.y0 && cy < o.y1 {
				f := fit{n, n.x0 + free, n.x1}
				if c.Align == "c" {
					f.x0, f.x1 = n.x0+free/2, n.x1-free/2
				}
				fits = append(fits, f)
				break
			}
		}
	}
	for _, f := range fits {
		f.n.x0, f.n.x1 = f.x0, f.x1
	}
}

// textWidth is about how wide the game draws a text, in its pixels.
func textWidth(s, font string) int {
	per := 7
	switch font {
	case "m":
		per = 11
	case "t":
		per = 6
	}
	n := 4
	for _, r := range s {
		if r >= 0x2e80 {
			n += per
		}
		n += per
	}
	return n
}

// endLabels ends a text where the next thing on its line starts: many Mods give a name the
// whole line and draw buttons over its empty rest (Performance Optimizer's keys). As one rect
// it would keep everything on that line from standing side by side.
func endLabels(nodes []*wnode) {
	for _, n := range nodes {
		if n.row == nil || n.row.Kind != "label" {
			continue
		}
		cy := (n.y0 + n.y1) / 2
		for _, o := range nodes {
			if o == n || o.line || o.in != n.in || o.x0 < n.x0+labelLeast || o.x0 >= n.x1 || o.y1-o.y0 < (n.y1-n.y0)/2 {
				continue
			}
			if oy := (o.y0 + o.y1) / 2; oy > n.y0 && oy < n.y1 && cy > o.y0 && cy < o.y1 {
				n.x1 = o.x0
			}
		}
	}
}

// endLines ends a text under its last line when something else starts in the empty rest of its
// rect (Mod Settings Framework's restart note reaches into the list under it).
func endLines(nodes, boxes []*wnode) {
	all := append([]*wnode(nil), nodes...)
	for _, b := range boxes {
		if b != nil {
			all = append(all, b)
		}
	}
	for _, n := range nodes {
		if n.row == nil || n.row.Kind != "label" || n.x1 <= n.x0 {
			continue
		}
		line := 22
		switch n.row.Font {
		case "m":
			line = 29
		case "t":
			line = 18
		}
		lines := (textWidth(n.row.Label, n.row.Font) + n.x1 - n.x0 - 1) / (n.x1 - n.x0)
		for _, o := range all {
			if o != n && o.in == n.in && o.x0 < n.x1 && o.x1 > n.x0 && o.y0 < n.y1-cutSlack && o.y0 >= n.y0+lines*line {
				n.y1 = o.y0
			}
		}
	}
}

// labelLeast is the least width endLabels leaves a text. With less, both share the line: one of
// them is written at its right end ("Stats cache settings … [Expand]", Missile Girl).
const labelLeast = 60

// endAtContent ends a scroll view where its content does when something else is drawn over
// its empty rest (Level Up! puts the next list's heading there): as one rect it would hold
// the heading away from its list.
func endAtContent(nodes, boxes []*wnode) {
	all := append([]*wnode(nil), nodes...)
	for _, b := range boxes {
		if b != nil {
			all = append(all, b)
		}
	}
	for i, b := range boxes {
		if b == nil || b.box != "scroll" {
			continue
		}
		end := b.y0
		for _, n := range all {
			if n.in == i+1 {
				end = max(end, n.y1)
			}
		}
		if end == b.y0 || end >= b.y1 {
			continue
		}
		for _, n := range all {
			if n != b && n.in == b.in && n.x0 < b.x1 && n.x1 > b.x0 && n.y0 >= end-cutSlack && n.y0 < b.y1-cutSlack {
				b.y1 = end
				break
			}
		}
	}
}

// controlNodes is one node per control, its rect joined with the rect of the label it took.
func controlNodes(w *logs.SettingsWindow, rows []WindowRow) []*wnode {
	var nodes []*wnode
	for i := range w.Controls {
		c := &w.Controls[i]
		n := &wnode{x0: c.R[0], y0: c.R[1], x1: c.R[0] + c.R[2], y1: c.R[1] + c.R[3], order: i, row: &rows[i], in: c.In}
		if rectOK(c.LR) {
			l := &wnode{x0: c.LR[0], y0: c.LR[1], x1: c.LR[0] + c.LR[2], y1: c.LR[1] + c.LR[3]}
			// a text drawn in the same rect as the label this control took, or left of it on the
			// same line, is its real label, and the one it took a note beside it ("Hygiene
			// need rate" … "100%"); a text at the right end of that rect is the note
			if k := len(nodes) - 1; k >= 0 && nodes[k].row != nil && nodes[k].row.Kind == "label" && nodes[k].in == c.In && sameLine(nodes[k], l) && !readoutBefore(w, nodes[k], l) {
				if w.Controls[nodes[k].order].Align == "r" && nodes[k].x1 > l.x0 {
					n.row.Note = nodes[k].row.Label
				} else {
					n.row.Note, n.row.Label = n.row.Label, nodes[k].row.Label
				}
				if n.row.Tip == "" {
					n.row.Tip = nodes[k].row.Tip
				}
				l.x0, l.x1 = min(l.x0, nodes[k].x0), max(l.x1, nodes[k].x1)
				nodes = nodes[:k]
			}
			n.row.BoxFirst = c.Kind == "checkbox" && n.x1 <= l.x0+cutSlack
			if l.y1 <= n.y0+cutSlack {
				n.row.LabelTop = true
			} else if span := max(n.x1, l.x1) - min(n.x0, l.x0); l.x1 <= n.x0+cutSlack {
				n.row.LabelW = pct(n.x0-min(n.x0, l.x0), span)
			}
			n.x0, n.y0, n.x1, n.y1 = min(n.x0, l.x0), min(n.y0, l.y0), max(n.x1, l.x1), max(n.y1, l.y1)
		}
		nodes = append(nodes, n)
	}
	return nodes
}

// readoutBefore reports that n, a number at the right end of a rect left of the label l, is the
// readout of the slider before it, not part of l's name (Weathering's columns of sliders).
func readoutBefore(w *logs.SettingsWindow, n, l *wnode) bool {
	c := &w.Controls[n.order]
	return c.Align == "r" && n.x1 <= l.x0 && c.Label != "" && c.Label[0] >= '0' && c.Label[0] <= '9'
}

// tabNodes joins the tabs of one row (the game draws them overlapping, the chosen one last)
// into one node that holds them from left to right.
func tabNodes(nodes []*wnode) []*wnode {
	var out []*wnode
	var strips []*wnode
	for _, n := range nodes {
		if n.row == nil || n.row.Kind != "tab" {
			out = append(out, n)
			continue
		}
		var strip *wnode
		for _, s := range strips {
			if s.in == n.in && n.y0 < s.y1 && n.y1 > s.y0 {
				strip = s
			}
		}
		if strip == nil {
			strip = &wnode{x0: n.x0, y0: n.y0, x1: n.x1, y1: n.y1, order: n.order, box: "tabs", in: n.in}
			strips = append(strips, strip)
			out = append(out, strip)
		}
		strip.kids = append(strip.kids, n)
		strip.x0, strip.y0, strip.x1, strip.y1 = min(strip.x0, n.x0), min(strip.y0, n.y0), max(strip.x1, n.x1), max(strip.y1, n.y1)
	}
	for _, s := range strips {
		sort.SliceStable(s.kids, func(i, j int) bool { return s.kids[i].x0 < s.kids[j].x0 })
	}
	return out
}

// sameLine: a is drawn on b's line, in its rect or ending where b starts.
func sameLine(a, b *wnode) bool {
	if abs(a.y0-b.y0) > cutSlack || abs(a.y1-b.y1) > cutSlack {
		return false
	}
	return abs(a.x0-b.x0) <= cutSlack && abs(a.x1-b.x1) <= cutSlack || a.x1 <= b.x0+cutSlack
}

// placeNode puts n into the frame that holds it: the scroll view it was drawn in, or the
// smallest section of the same scroll view that holds its middle; else into top.
func placeNode(n *wnode, boxes []*wnode, top []*wnode) []*wnode {
	parent := (*wnode)(nil)
	if n.in > 0 && n.in <= len(boxes) && boxes[n.in-1] != nil && boxes[n.in-1].box == "scroll" && boxes[n.in-1] != n {
		parent = boxes[n.in-1]
	}
	cx, cy := (n.x0+n.x1)/2, (n.y0+n.y1)/2
	area := func(o *wnode) int { return (o.x1 - o.x0) * (o.y1 - o.y0) }
	best := 0
	for _, s := range boxes {
		if s == nil || s == n || s.box != "section" || s.in != n.in || cx < s.x0 || cx > s.x1 || cy < s.y0 || cy > s.y1 {
			continue
		}
		if n.box != "" && n.box != "tabs" && area(s) <= area(n) {
			continue // a frame is held only by a larger one
		}
		if a := area(s); best == 0 || a < best {
			best, parent = a, s
		}
	}
	if parent == nil {
		return append(top, n)
	}
	parent.kids = append(parent.kids, n)
	return top
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// pct is part of whole in percent, to a tenth.
func pct(part, whole int) float64 {
	if whole <= 0 {
		return 0
	}
	p := float64(part) * 100 / float64(whole)
	p = max(0, min(100, p))
	return float64(int(p*10+0.5)) / 10
}

// layoutNodes lays ns out in the horizontal range px0..px1, which the block fills: columns
// where a vertical line separates them and their rows do not line up (two lists side by
// side), else rows where a horizontal line separates them, else columns, else rows that
// overlap by a few pixels, else the drawing order.
func layoutNodes(ns []*wnode, px0, px1 int) *WindowBlock {
	if len(ns) == 1 {
		return leafBlock(ns[0])
	}
	bx0, bx1 := bounds(ns)
	px0, px1 = min(px0, bx0), max(px1, bx1)
	cols := splitNodes(ns, false)
	if len(cols) > 1 && !rowsAligned(cols) {
		return colsBlock(cols, px0, px1)
	}
	if rows := splitNodes(ns, true); len(rows) > 1 {
		return rowsBlock(rows, px0, px1)
	}
	if len(cols) > 1 {
		return colsBlock(cols, px0, px1)
	}
	// lines whose rects reach a little into the next one (a slider drawn lower than its row)
	if rows := splitNodesBy(ns, true, rowOverlap); len(rows) > 1 {
		return rowsBlock(rows, px0, px1)
	}
	// rects that overlap both ways: the drawing order, one under the other
	sorted := append([]*wnode(nil), ns...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].order < sorted[j].order })
	groups := make([][]*wnode, len(sorted))
	for i, n := range sorted {
		groups[i] = []*wnode{n}
	}
	b := rowsBlock(groups, px0, px1)
	for _, it := range b.Items {
		it.Gap = 0
	}
	return b
}

// rowsBlock stacks groups, each at its own place across px0..px1.
func rowsBlock(groups [][]*wnode, px0, px1 int) *WindowBlock {
	b := &WindowBlock{Dir: "rows"}
	bottom := 0
	for i, g := range groups {
		x0, x1 := bounds(g)
		y0, y1 := boundsY(g)
		item := layoutNodes(g, x0, x1)
		item.X, item.W = pct(x0-px0, px1-px0), pct(x1-x0, px1-px0)
		if i > 0 {
			item.Gap = max(0, y0-bottom)
		}
		bottom = max(bottom, y1)
		b.Items = append(b.Items, item)
	}
	return b
}

// colsBlock puts groups side by side across px0..px1, each after the one before it.
func colsBlock(groups [][]*wnode, px0, px1 int) *WindowBlock {
	b := &WindowBlock{Dir: "cols"}
	end := px0
	for _, g := range groups {
		x0, x1 := bounds(g)
		item := layoutNodes(g, x0, x1)
		item.X, item.W = pct(x0-end, px1-px0), pct(x1-x0, px1-px0)
		end = x1
		b.Items = append(b.Items, item)
	}
	return b
}

// rowsAligned: the columns are the cells of the same rows (a label column and a field
// column), not lists of their own: nearly every rect of the shorter column starts and ends
// level with one of the longest.
func rowsAligned(cols [][]*wnode) bool {
	long, short := cols[0], cols[1]
	for _, c := range cols[1:] {
		if len(c) > len(long) {
			long, short = c, long
		} else if len(c) < len(short) || short == nil {
			short = c
		}
	}
	if len(long) < 2 {
		return true // one row: nothing to keep level
	}
	level := 0
	for _, n := range short {
		for _, o := range long {
			if abs(n.y0-o.y0) <= cutSlack && abs(n.y1-o.y1) <= cutSlack {
				level++
				break
			}
		}
	}
	return level*5 >= len(short)*4
}

// leafBlock is one node as a block: a control, a separator, or a frame with what it holds.
func leafBlock(n *wnode) *WindowBlock {
	switch {
	case n.line:
		return &WindowBlock{Line: true}
	case n.box == "tabs":
		b := &WindowBlock{Dir: "cols", Box: "tabs"}
		for _, k := range n.kids {
			b.Items = append(b.Items, &WindowBlock{Row: k.row})
		}
		return b
	case n.box != "":
		if len(n.kids) == 0 {
			return &WindowBlock{Dir: "rows", Box: boxName(n.box)}
		}
		// a scroll view's content starts wherever the Mod's view rect did: its own bounds
		x0, x1 := n.x0, n.x1
		if n.box == "scroll" {
			x0, x1 = bounds(n.kids)
			x0, x1 = min(x0, n.x0), max(x1, n.x0+(n.x1-n.x0))
		}
		in := layoutNodes(n.kids, x0, x1)
		if in.Dir != "rows" || in.Box != "" {
			in.X, in.W = 0, 100
			in = &WindowBlock{Dir: "rows", Items: []*WindowBlock{in}}
		}
		in.Box = boxName(n.box)
		return in
	}
	return &WindowBlock{Row: n.row}
}

// boxName: only a section is drawn framed; a scroll view is just its content (the page
// scrolls).
func boxName(kind string) string {
	if kind == "section" {
		return "section"
	}
	return ""
}

func bounds(ns []*wnode) (int, int) {
	x0, x1 := ns[0].x0, ns[0].x1
	for _, n := range ns[1:] {
		x0, x1 = min(x0, n.x0), max(x1, n.x1)
	}
	return x0, x1
}

func boundsY(ns []*wnode) (int, int) {
	y0, y1 := ns[0].y0, ns[0].y1
	for _, n := range ns[1:] {
		y0, y1 = min(y0, n.y0), max(y1, n.y1)
	}
	return y0, y1
}

// splitNodes groups ns along one axis (rows: by y) wherever a straight line passes between
// them; one group when none does.
func splitNodes(ns []*wnode, rows bool) [][]*wnode { return splitNodesBy(ns, rows, cutSlack) }

// splitNodesBy is splitNodes with groups that may overlap by slack pixels.
func splitNodesBy(ns []*wnode, rows bool, slack int) [][]*wnode {
	lo := func(n *wnode) int {
		if rows {
			return n.y0
		}
		return n.x0
	}
	hi := func(n *wnode) int {
		if rows {
			return n.y1
		}
		return n.x1
	}
	sorted := append([]*wnode(nil), ns...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if lo(sorted[i]) != lo(sorted[j]) {
			return lo(sorted[i]) < lo(sorted[j])
		}
		return sorted[i].order < sorted[j].order
	})
	var groups [][]*wnode
	end := 0
	for i, n := range sorted {
		if i > 0 && lo(n) < end-slack {
			groups[len(groups)-1] = append(groups[len(groups)-1], n)
			end = max(end, hi(n))
			continue
		}
		groups = append(groups, []*wnode{n})
		end = max(end, hi(n))
	}
	return groups
}

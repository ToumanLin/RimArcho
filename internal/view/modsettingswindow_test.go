package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// flat is a layout as one line per block: its direction or control, indented by depth.
func flat(b *WindowBlock, depth int, out *[]string) {
	pad := strings.Repeat(" ", depth)
	switch {
	case b == nil:
		*out = append(*out, "nil")
	case b.Line:
		*out = append(*out, pad+"line")
	case b.Row != nil:
		s := pad + b.Row.Kind + " " + b.Row.Label
		if b.Row.Note != "" {
			s += " /" + b.Row.Note
		}
		*out = append(*out, s)
	default:
		*out = append(*out, strings.TrimSpace(pad+b.Dir+" "+b.Box))
		if depth == 0 {
			(*out)[len(*out)-1] = strings.TrimSpace(b.Dir + " " + b.Box)
		} else {
			(*out)[len(*out)-1] = pad + strings.TrimSpace(b.Dir+" "+b.Box)
		}
		for _, it := range b.Items {
			flat(it, depth+1, out)
		}
	}
}

func rowsOf(w *logs.SettingsWindow) []WindowRow {
	rows := make([]WindowRow, len(w.Controls))
	for i := range w.Controls {
		rows[i] = windowRow(&w.Controls[i], nil, nil, false)
	}
	return rows
}

// 16 §2.9 "The game's window": tabs (drawn overlapping, the chosen one last) become one strip
// in their order; a frame holds what is drawn in it; two lists whose rows do not line up are
// columns, each with its own rows and separators; a text drawn in the rect of the label a
// slider took is the slider's label, and the one it took its note.
func TestWindowLayoutColumns(t *testing.T) {
	t.Parallel()
	w := &logs.SettingsWindow{Size: []int{864, 664}, Controls: []logs.SettingsControl{
		{Kind: "tab", Label: "Extra", Value: "False", R: []int{190, 44, 200, 32}},
		{Kind: "tab", Label: "Main", Value: "True", R: []int{0, 44, 200, 32}},
		{Kind: "button", Label: "Wiki", R: []int{50, 85, 233, 24}},
		{Kind: "checkbox", Label: "Pets", Value: "True", R: []int{10, 121, 273, 22}},
		{Kind: "checkbox", Label: "Guests", Value: "False", R: []int{10, 145, 273, 22}},
		{Kind: "slider", Label: "Range: 20", Value: "20", Min: "5", Max: "50", R: []int{10, 195, 273, 22}, LR: []int{10, 171, 273, 22}},
		{Kind: "label", Label: "Need rate", R: []int{300, 85, 265, 22}, Tip: "how fast"},
		{Kind: "slider", Label: "100%", Value: "10", Min: "0", Max: "19", R: []int{576, 85, 255, 22}, LR: []int{300, 85, 265, 22}},
		{Kind: "label", Label: "Flush size", R: []int{300, 133, 265, 22}},
		{Kind: "slider", Label: "50%", Value: "3", Min: "0", Max: "6", R: []int{576, 133, 255, 22}, LR: []int{300, 133, 265, 22}},
	}, Boxes: []logs.SettingsBox{
		{Kind: "section", R: []int{0, 75, 864, 549}},
		{Kind: "line", R: []int{10, 115, 273, 1}},
		{Kind: "line", R: []int{300, 121, 531, 1}},
	}}
	rows := rowsOf(w)
	var got []string
	flat(windowLayout(w, rows), 0, &got)
	want := []string{
		"rows",
		" cols tabs", "  tab Main", "  tab Extra",
		" rows section",
		"  cols",
		"   rows", "    button Wiki", "    line", "    checkbox Pets", "    checkbox Guests", "    slider Range: 20",
		"   rows", "    slider Need rate /100%", "    line", "    slider Flush size /50%",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("layout:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if r := rows[5]; !r.LabelTop || r.Pos < 0.33 || r.Pos > 0.34 {
		t.Errorf("a label above its slider, the value a third along: %+v", r)
	}
	if r := rows[7]; r.LabelTop || r.LabelW < 45 || r.LabelW > 55 || r.Tip != "how fast" {
		t.Errorf("a label left of its slider keeps its share and its tooltip: %+v", r)
	}
}

// Cells of the same rows (a label column and a button column that line up) stay rows; a
// record without rects (Archo Monitor before 0.14.0) has no layout; rects that overlap both
// ways fall back to the drawing order.
func TestWindowLayoutRowsAndFallbacks(t *testing.T) {
	t.Parallel()
	w := &logs.SettingsWindow{Size: []int{800, 600}, Controls: []logs.SettingsControl{
		{Kind: "label", Label: "General", R: []int{0, 0, 800, 30}, Font: "m"},
		{Kind: "label", Label: "Key", R: []int{0, 40, 400, 30}},
		{Kind: "button", Label: "None", R: []int{400, 40, 400, 30}},
		{Kind: "label", Label: "Mode", R: []int{0, 74, 400, 30}},
		{Kind: "button", Label: "Fast", R: []int{400, 74, 400, 30}},
		{Kind: "checkbox", Label: "In a scroll view", Value: "True", R: []int{0, 120, 780, 24}, In: 1},
		{Kind: "checkbox", Label: "Below its end", Value: "True", R: []int{0, 900, 780, 24}, In: 1},
		{Kind: "button", Label: "Reset", R: []int{0, 560, 200, 30}},
	}, Boxes: []logs.SettingsBox{{Kind: "scroll", R: []int{0, 110, 800, 440}}}}
	var got []string
	flat(windowLayout(w, rowsOf(w)), 0, &got)
	want := []string{"rows", " label General", " cols", "  label Key", "  button None", " cols", "  label Mode", "  button Fast",
		" rows", "  checkbox In a scroll view", "  checkbox Below its end", " button Reset"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("layout:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	old := &logs.SettingsWindow{Controls: []logs.SettingsControl{{Kind: "label", Label: "General"}, {Kind: "checkbox", Label: "Raids", Value: "True"}}}
	if l := windowLayout(old, rowsOf(old)); l != nil {
		t.Errorf("a record without rects has no layout: %+v", l)
	}
	// a heading drawn over the empty end of the list above stays with its own list
	lists := &logs.SettingsWindow{Size: []int{800, 600}, Controls: []logs.SettingsControl{
		{Kind: "label", Label: "Level up", R: []int{0, 40, 263, 24}}, {Kind: "checkbox", Label: "Sound", R: []int{10, 64, 253, 24}, In: 1},
		{Kind: "label", Label: "Level down", R: []int{0, 332, 263, 24}}, {Kind: "checkbox", Label: "Text", R: []int{10, 356, 253, 24}, In: 2}},
		Boxes: []logs.SettingsBox{{Kind: "scroll", R: []int{10, 64, 268, 292}}, {Kind: "scroll", R: []int{10, 356, 268, 292}}}}
	got = nil
	flat(windowLayout(lists, rowsOf(lists)), 0, &got)
	if g := strings.Join(got, "|"); g != "rows| label Level up| rows|  checkbox Sound| label Level down| rows|  checkbox Text" {
		t.Errorf("a heading over the end of the list above: %v", g)
	}
	// a slider drawn lower than its row reaches into the next row: still one row each
	low := &logs.SettingsWindow{Controls: []logs.SettingsControl{
		{Kind: "label", Label: "Need_Beauty", R: []int{10, 341, 400, 22}}, {Kind: "slider", R: []int{567, 346, 223, 22}}, {Kind: "checkbox", R: []int{800, 341, 24, 24}},
		{Kind: "label", Label: "Pawn:DrawPos", R: []int{10, 365, 400, 22}}, {Kind: "slider", R: []int{567, 370, 223, 22}}, {Kind: "checkbox", R: []int{800, 365, 24, 24}},
		{Kind: "button", Label: "Reset", R: []int{10, 389, 814, 22}}}}
	got = nil
	flat(windowLayout(low, rowsOf(low)), 0, &got)
	if g := strings.Join(got, "|"); g != "rows| cols|  label Need_Beauty|  slider |  checkbox | cols|  label Pawn:DrawPos|  slider |  checkbox | button Reset" {
		t.Errorf("rows that overlap by a few pixels: %v", g)
	}
	mess := &logs.SettingsWindow{Controls: []logs.SettingsControl{
		{Kind: "label", Label: "b", R: []int{0, 0, 100, 100}}, {Kind: "label", Label: "a", R: []int{50, 50, 100, 100}}}}
	got = nil
	flat(windowLayout(mess, rowsOf(mess)), 0, &got)
	if strings.Join(got, "|") != "rows| label b| label a" {
		t.Errorf("overlapping rects keep the drawing order: %v", got)
	}
}

// A control with a setting behind it shows the file's value and changes here; one whose key
// the file does not store changes when Archo Monitor read the key from the Mod, and shows the
// Mod's default once the file changed since the record; the rest only show.
func TestWindowRowValues(t *testing.T) {
	t.Parallel()
	sc := &app.SettingsContent{Values: []app.SettingValue{{Key: "raids", Kind: "bool", Value: "True"}, {Key: "Scale", Kind: "number", Value: "1.5"}, {Key: "names", Kind: "list", Items: 2}}}
	stored := map[string]*app.SettingValue{}
	for i := range sc.Values {
		stored[sc.Values[i].Key] = &sc.Values[i]
	}
	row := func(c logs.SettingsControl, older bool) WindowRow { return windowRow(&c, sc, stored, older) }
	// Monitor 0.19.0: the game's own readout beside a slider, dropped once the value differs
	if r := windowRow(&logs.SettingsControl{Kind: "slider", Label: "Relocation", Value: "1", Min: "0", Max: "15", Note: "1 tiles"}, nil, nil, false); r.Note != "1 tiles" {
		t.Errorf("a slider's readout: %+v", r)
	}

	r := row(logs.SettingsControl{Kind: "checkbox", Label: "Raids", Value: "False", Field: "raids", Type: "bool", Key: "raids", Default: "False"}, true)
	if r.Edit != "bool" || r.Name != "raids" || !r.Stored || r.Old != "True" || r.Value != "True" || r.Text != T("On") {
		t.Errorf("a stored value: %+v", r)
	}
	// the key by the field's name when ExposeData did not say, and the label follows the value
	r = row(logs.SettingsControl{Kind: "slider", Label: "Scale: 0.75", Value: "0.75", Min: "0", Max: "3", Field: "scale", Type: "float", ByValue: true}, true)
	if r.Edit != "number" || r.Name != "Scale" || r.Value != "1.5" || r.Label != "Scale: 1.5" || r.Pos != 0.5 {
		t.Errorf("a stored value under the field's name: %+v", r)
	}
	r = row(logs.SettingsControl{Kind: "checkbox", Label: "Pets", Value: "True", Field: "pets", Type: "bool", Key: "allowPets", Default: "False"}, false)
	if r.Edit != "bool" || r.Name != "allowPets" || r.Stored || r.Old != "" || r.Value != "True" {
		t.Errorf("a value not stored, the file unchanged: %+v", r)
	}
	if r = row(logs.SettingsControl{Kind: "checkbox", Label: "Pets", Value: "True", Field: "pets", Type: "bool", Key: "allowPets", Default: "False"}, true); r.Value != "False" || r.Edit != "bool" {
		t.Errorf("a value not stored any more is at the Mod's default: %+v", r)
	}
	for _, c := range []logs.SettingsControl{
		{Kind: "checkbox", Label: "No field", Value: "True"},
		{Kind: "checkbox", Label: "No key, not stored", Value: "True", Field: "other", Type: "bool"},
		{Kind: "radio", Label: "Mode", Value: "True", Field: "raids", Type: "bool", Key: "raids"},
		{Kind: "text", Label: "A list's field", Value: "x", Field: "names", Type: "string", Key: "names"},
	} {
		if r := row(c, false); r.Edit != "" {
			t.Errorf("%s changes only in the game: %+v", c.Label, r)
		}
	}
	// no readable file: nothing changes here
	c := logs.SettingsControl{Kind: "checkbox", Label: "Raids", Value: "False", Field: "raids", Type: "bool", Key: "raids"}
	if r := windowRow(&c, nil, nil, false); r.Edit != "" || r.Value != "False" {
		t.Errorf("without a file: %+v", r)
	}
	for _, x := range [][4]string{{"Range: 20", "20", "35", "Range: 35"}, {"20 cells (max 120)", "20", "35", "35 cells (max 120)"}, {"Level 2.5", "2", "3", "Level 2.5"}, {"Speed", "1", "2", "Speed"}} {
		if got := relabel(x[0], x[1], x[2]); got != x[3] {
			t.Errorf("relabel(%q, %s, %s) = %q, want %q", x[0], x[1], x[2], got, x[3])
		}
	}
}

// A list whose recorded lines each start a window's width further right (Cherry Picker) is
// laid out as lines under each other, not as columns a letter wide (16 §2.9).
func TestWindowLayoutPullsStrayLines(t *testing.T) {
	t.Parallel()
	w := &logs.SettingsWindow{Size: []int{864, 664}, Boxes: []logs.SettingsBox{{Kind: "scroll", R: []int{0, 70, 864, 554}}}}
	for i := range 4 {
		w.Controls = append(w.Controls, logs.SettingsControl{Kind: "label", Label: "Item", R: []int{32 + 851*i, 92 + 22*i, 385, 22}, In: 1},
			logs.SettingsControl{Kind: "checkbox", Label: "on", Value: "True", R: []int{810 + 851*i, 92 + 22*i, 24, 22}, LR: []int{417 + 851*i, 92 + 22*i, 393, 22}, In: 1})
	}
	b := windowLayout(w, rowsOf(w))
	if b.Dir != "rows" || len(b.Items) != 4 {
		var got []string
		flat(b, 0, &got)
		t.Fatalf("layout:\n%s", strings.Join(got, "\n"))
	}
	for _, it := range b.Items {
		if it.X > 5 || it.W < 80 {
			t.Fatalf("a line at %v%%, %v%% wide", it.X, it.W)
		}
	}
}

// Of two texts in a slider's label rect, the one at the right end is its readout, in either
// drawing order (16 §2.9; Pick Up And Haul draws the readout first).
func TestWindowLayoutReadoutDrawnFirst(t *testing.T) {
	t.Parallel()
	slider := logs.SettingsControl{Kind: "slider", Value: "20", R: []int{0, 280, 864, 22}, LR: []int{0, 256, 864, 22}}
	name := logs.SettingsControl{Kind: "label", Label: "Free space", R: []int{0, 256, 864, 22}}
	readout := logs.SettingsControl{Kind: "label", Label: "20%", Align: "r", R: []int{0, 256, 864, 22}}
	for _, first := range []logs.SettingsControl{readout, name} {
		c := slider
		c.Label = name.Label
		if first.Label == name.Label {
			c.Label = readout.Label
		}
		w := &logs.SettingsWindow{Size: []int{864, 714}, Controls: []logs.SettingsControl{first, c}}
		rows := rowsOf(w)
		windowLayout(w, rows)
		if r := rows[1]; r.Label != "Free space" || r.Note != "20%" {
			t.Fatalf("%q drawn first: label %q, note %q", first.Label, r.Label, r.Note)
		}
	}
	// a number left of the name's rect is the readout of the slider before
	left := readout
	left.R = []int{433, 256, 48, 22}
	next := slider
	next.Label, next.LR = "Speed", []int{485, 256, 162, 22}
	w := &logs.SettingsWindow{Size: []int{1200, 714}, Controls: []logs.SettingsControl{left, next}}
	rows := rowsOf(w)
	windowLayout(w, rows)
	if r := rows[1]; r.Label != "Speed" || r.Note != "" {
		t.Fatalf("after another slider's readout: label %q, note %q", r.Label, r.Note)
	}
}

// Texts drawn in one rect, at its left, middle and right end, stand side by side in that order;
// a centred text alone on its line keeps its rect (16 §2.9).
func TestWindowLayoutAlignedTexts(t *testing.T) {
	t.Parallel()
	w := &logs.SettingsWindow{Size: []int{864, 714}, Controls: []logs.SettingsControl{
		{Kind: "label", Label: "[Expand]", Font: "t", Align: "r", R: []int{10, 100, 800, 20}},
		{Kind: "label", Label: "Stats cache", Font: "t", R: []int{30, 100, 780, 20}},
		{Kind: "label", Label: "Wear", R: []int{0, 140, 400, 22}},
		{Kind: "label", Label: "50.00%", Align: "c", R: []int{430, 140, 400, 22}},
		{Kind: "label", Label: "0", R: []int{430, 140, 400, 22}},
		{Kind: "label", Label: "1", Align: "r", R: []int{430, 140, 400, 22}},
		{Kind: "label", Label: "Alone", Align: "c", R: []int{0, 180, 400, 22}},
	}}
	var got []string
	flat(windowLayout(w, rowsOf(w)), 0, &got)
	want := []string{
		"rows",
		" cols", "  label Stats cache", "  label [Expand]",
		" cols", "  label Wear", "  label 0", "  label 50.00%", "  label 1",
		" label Alone",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("layout:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A name whose rect spans the whole line ends where the next thing on that line starts, so
// what is drawn over its empty rest stands beside it; a column of names and the controls drawn
// after them, a few pixels off, are the rows they look like (16 §2.9).
func TestWindowLayoutNamesUnderControls(t *testing.T) {
	t.Parallel()
	w := &logs.SettingsWindow{Size: []int{864, 714}, Controls: []logs.SettingsControl{
		{Kind: "button", Label: "LCtrl", R: []int{145, 244, 50, 24}},
		{Kind: "button", Label: "None", R: []int{219, 244, 50, 24}},
		{Kind: "label", Label: "Hiding key", R: []int{10, 244, 389, 22}},
		{Kind: "label", Label: "Tight", R: []int{0, 276, 280, 22}},
		{Kind: "label", Label: "Average", R: []int{0, 300, 280, 22}},
		{Kind: "text", Value: "6.5", R: []int{665, 274, 116, 22}},
		{Kind: "slider", Value: "6.5", R: []int{297, 274, 358, 22}},
		{Kind: "text", Value: "16.5", R: []int{665, 298, 116, 22}},
		{Kind: "slider", Value: "16.5", R: []int{297, 298, 358, 22}},
	}}
	var got []string
	flat(windowLayout(w, rowsOf(w)), 0, &got)
	want := []string{
		"rows",
		" cols", "  label Hiding key", "  button LCtrl", "  button None",
		" cols", "  label Tight", "  slider ", "  text ",
		" cols", "  label Average", "  slider ", "  text ",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("layout:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// 16 §2.9 "The game's window": a text whose rect reaches into the list under it ends at its last
// line, so the list and what is beside the text keep their places (Mod Settings Framework); a
// checkbox drawn before its text says so.
func TestWindowLayoutNoteOverTheList(t *testing.T) {
	t.Parallel()
	note := "Some changes might require you to restart the game to take effect!"
	w := &logs.SettingsWindow{Size: []int{864, 714}, Controls: []logs.SettingsControl{
		{Kind: "checkbox", Label: "Steel does not burn", Value: "True", R: []int{810, 80, 24, 24}, LR: []int{4, 80, 802, 22}, In: 1},
		{Kind: "checkbox", Label: "Only when drafted", Value: "True", R: []int{4, 110, 24, 24}, LR: []int{52, 110, 300, 24}, In: 1},
		{Kind: "button", Label: "Reset", R: []int{684, 0, 150, 35}},
		{Kind: "label", Label: note, Font: "t", R: []int{464, 0, 200, 50}},
	}, Boxes: []logs.SettingsBox{{Kind: "scroll", R: []int{0, 40, 864, 634}}}}
	var got []string
	rows := rowsOf(w)
	flat(windowLayout(w, rows), 0, &got)
	want := "rows\n cols\n  label " + note + "\n  button Reset\n rows\n  checkbox Steel does not burn\n  checkbox Only when drafted"
	if s := strings.Join(got, "\n"); s != want {
		t.Errorf("layout:\n%s\nwant:\n%s", s, want)
	}
	if rows[0].BoxFirst || !rows[1].BoxFirst {
		t.Errorf("box before its text: %v, %v", rows[0].BoxFirst, rows[1].BoxFirst)
	}
}

// 16 §2.9 "The game's window": settings in a column right of the window, which the player never
// sees in the game (More Pause Events' list ran out of height), stand under the rest, not beside
// it; in a scroll view that place may be reached by scrolling, and stays.
func TestWindowLayoutColumnPastTheWindow(t *testing.T) {
	t.Parallel()
	w := &logs.SettingsWindow{Size: []int{864, 664}, Controls: []logs.SettingsControl{
		{Kind: "label", Label: "Events", R: []int{0, 80, 864, 22}},
		{Kind: "checkbox", Label: "Berserk", Value: "True", R: []int{0, 116, 864, 22}},
		{Kind: "checkbox", Label: "Idle", Value: "True", R: []int{0, 140, 864, 22}},
		{Kind: "checkbox", Label: "Slaughter", Value: "False", R: []int{881, 80, 864, 22}},
		{Kind: "checkbox", Label: "Social fight", Value: "False", R: []int{881, 104, 864, 22}},
	}}
	var got []string
	flat(windowLayout(w, rowsOf(w)), 0, &got)
	want := "rows\n label Events\n checkbox Berserk\n checkbox Idle\n checkbox Slaughter\n checkbox Social fight"
	if s := strings.Join(got, "\n"); s != want {
		t.Errorf("layout:\n%s\nwant:\n%s", s, want)
	}
	w.Boxes = []logs.SettingsBox{{Kind: "scroll", R: []int{0, 80, 864, 500}}}
	for i := range w.Controls {
		w.Controls[i].In = 1
	}
	got = nil
	flat(windowLayout(w, rowsOf(w)), 0, &got)
	if s := strings.Join(got, "\n"); s == want {
		t.Errorf("a scroll view's own columns were folded:\n%s", s)
	}
}

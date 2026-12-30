//go:build windows || cgo

package gui

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16SearchSections: the sections the search offers are the ones the pages name, and a
// numbered area with a heading says its place, or "" when the search leaves it out, so a new
// section is not forgotten (16 §3.5).
func TestRule16SearchSections(t *testing.T) {
	files, err := filepath.Glob("assets/js/*.js")
	if err != nil || len(files) == 0 {
		t.Fatal(err, len(files))
	}
	named := map[string]bool{}
	call := regexp.MustCompile(`\barea\(`)
	literal := regexp.MustCompile(`"((?:needs|textures|env|review)#[a-z0-9]+)"|placed\("([a-z]+)"`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		for _, m := range literal.FindAllStringSubmatch(src, -1) {
			if m[2] != "" {
				m[1] = view.PageNeeds + "#" + m[2]
			}
			named[m[1]] = true
		}
		for _, at := range call.FindAllStringIndex(src, -1) {
			if before := src[max(0, at[0]-10):at[0]]; strings.HasSuffix(before, "function ") || strings.LastIndex(src[:at[0]], "//") > strings.LastIndex(src[:at[0]], "\n") {
				continue
			}
			args := callArgs(src[at[1]:])
			if len(args) > 1 && args[1] != "null" && len(args) < 4 {
				t.Errorf("%s: area(%s): a heading needs its place (view.PageSections), or \"\" when the search leaves it out", f, strings.Join(args, ", "))
			}
		}
	}
	want := map[string]bool{}
	for _, s := range view.PageSections {
		want[s.Page+"#"+s.ID] = true
		if !named[s.Page+"#"+s.ID] {
			t.Errorf("view.PageSections has %s#%s, no page names it", s.Page, s.ID)
		}
	}
	for id := range named {
		if !want[id] {
			t.Errorf("a page names the place %s, view.PageSections does not have it", id)
		}
	}
}

// callArgs are a call's arguments, src starting after its opening parenthesis.
func callArgs(src string) []string {
	var out []string
	depth, from, quote := 0, 0, rune(0)
	for i, c := range src {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case strings.ContainsRune("\"'`", c):
			quote = c
		case strings.ContainsRune("([{", c):
			depth++
		case c == ',' && depth == 0, c == ')' && depth == 0:
			if a := strings.TrimSpace(src[from:i]); a != "" || c == ',' {
				out = append(out, a)
			}
			if from = i + 1; c == ')' {
				return out
			}
		case strings.ContainsRune(")]}", c):
			depth--
		}
	}
	return out
}

// TestRule16SearchSettings: once the search has opened, a setting is found and says where it
// is; its place carries the page's own name for the row. The page's own area is not listed
// twice, as area and as section (16 §3.5).
func TestRule16SearchSettings(t *testing.T) {
	t.Parallel()
	_, api, _ := fixture(t)
	api.Board()
	find := func(q string) *view.PalEntry {
		got := api.Palette(q, view.PageNeeds, []string{"Memory 3 GB"})
		n := slices.IndexFunc(got, func(e view.PalEntry) bool { return e.Kind == view.PalPlace && strings.HasPrefix(e.ID, "settings@") })
		if n < 0 {
			return nil
		}
		return &got[n]
	}
	api.PaletteOpen()
	if e := find("proxy"); e == nil || !strings.HasSuffix(e.ID, "/Proxy") || !strings.HasPrefix(e.Where, "Settings › ") {
		t.Errorf("proxy: %+v", e)
	}
	memory := 0
	for _, e := range api.Palette("memory", view.PageNeeds, []string{"Memory 3 GB"}) {
		if strings.HasPrefix(e.Name, "Memory") {
			memory++
		}
	}
	if memory != 1 {
		t.Errorf("Memory is listed %d times", memory)
	}
}

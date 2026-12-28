package tui

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// The classic Windows console (conhost) draws a character of ambiguous East Asian width two
// cells wide when its font does, as every Chinese, Japanese or Korean console font has "●"
// and "…". The screen is laid out for one cell, so its rows grew past the window, wrapped,
// and left copies of themselves behind (VM round V2 2026-12-23). Such a console gets these
// one-cell signs instead; Windows Terminal and every other terminal keep the originals.
var narrowSigns = map[rune]string{
	'·': ".", '…': "~", '›': ">", '‹': "<", '→': ">", '←': "<", '↑': "^", '↓': "v", '—': "-", '–': "-",
	'“': `"`, '”': `"`, '‘': "'", '’': "'", '«': "<", '»': ">", '×': "x", '÷': "/", '±': "+", '⚠': "!", '−': "-",
	'✗': "x", '✓': "v", '↕': "|", '⇄': "=", 'µ': "u", '°': "o", '§': "S", '•': "*", '≈': "~", '≤': "<", '≥': ">",
	'─': "-", '│': "|", '┃': "|", '└': "+", '╭': "+", '╮': "+", '╰': "+", '╯': "+", '├': "+", '┤': "+",
	'▌': "|", '░': ".", '▲': "^", '▸': ">", '▾': "v", '►': ">", '▶': ">", '⌄': "v", '❯': ">", '✎': "e",
	'●': "*", '○': "o", '⬤': "*", '⬥': "*", '◉': "o", '▢': "#", '⬦': ".", '∆': "^", '⨯': "x", '◍': "@", '◌': ".",
	'ⓘ': "i", '◷': "t", '⇣': "v", '◫': "=", '↲': "<", '↨': "|", '≣': "=", '◊': "*", '⬡': "c", '⌂': "r", '◔': "%",
}

// fontless are signs those consoles' fonts (NSimSun, MS Gothic) mostly have no glyph for: they
// all draw as one empty box, so an error looked like a version mark (VM round of 1.3.3 V2).
// The console counts the box as one cell, so the width does not tell.
const fontless = "⬥◉▢⬦∆⨯◍◌ⓘ◷⬤⇣◫►↲↨≣◊⬡⌂◔▸▾▶⌄❯✎✓✗⇄"

// narrowed replaces the signs the console draws too wide; nil: none.
var narrowed *strings.Replacer

// setNarrow prepares narrowed for the runes wide says take two cells.
func setNarrow(wide func([]rune) map[rune]bool) {
	// every width in this package counts an ambiguous character as one cell; the library's
	// default follows the console's code page
	runewidth.DefaultCondition.EastAsianWidth = false
	signs := make([]rune, 0, len(narrowSigns))
	for r := range narrowSigns {
		signs = append(signs, r)
	}
	var pairs []string
	swap := wide(signs)
	if len(swap) > 0 {
		for _, r := range fontless {
			swap[r] = true
		}
	}
	for r := range swap {
		pairs = append(pairs, string(r), narrowSigns[r])
	}
	narrowed = nil
	if len(pairs) > 0 {
		narrowed = strings.NewReplacer(pairs...)
	}
}

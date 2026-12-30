# A search for every page, section and setting

2026-12-29. Proposal for GitHub #105 (a new player wants one search for "any section or subsection", such as "textures"). Nothing is built; the user picks an option. RimArcho at `5815463b0`. Mock-ups: `dist/sidebar-search/index.html` (not in git).

Claims are **[M]** measured on the offline memprobe host (synthetic data), **[R]** read in source, or **[I]** inferred.

## Summary

**Option A: one search with two entrances. A field at the head of the sidebar and `ctrl+k` open the same panel, which hangs under the field and also finds pages, sections and settings.**

## 1. Today

- `ctrl+k` and `:` open the command palette: 41 commands, Mods, the other lists and Game Configs, and the open page's numbered areas that have a heading **[R]** (`view.Commands`, `API.Palette`, `pageParts`).
- "textures" and `贴图` do find Texture optimisation **[M]**. The player never met the palette: with the mouse nothing on screen opens it, and the `ctrl+k` hint shows only in keyboard mode (after an arrow or Tab) **[R]** (`renderHints`, `entersKeyboardMode`).
- No result at all in the Chinese window for `材质`, `纹理`, `语言`, `代理`, `深色`, `镜像`, `备份`, `存档`, `性能`; in the English one for proxy, mirror, backup, performance, mcp, font, zoom **[M]**. "theme" and "dark" return only unrelated Mods, by scattered letters **[M]**.
- Game performance, All saves and Play review have no command, so the palette cannot open them **[R]**. No setting is an entry; 66 setting rows were drawn **[M]**.
- Areas exist only for the open page. Texture optimisation has none; only Diagnostics, Game performance, Search files, Game config and Play review gave named ones **[M]**.
- A word with no match offers `archo <word>` as a command to run, first in the list **[M]**.

## 2. Options

| | A (recommended) | B | C |
|---|---|---|---|
| Look | Panel under the field | Results replace the navigation | The palette at the bottom, opened from a field |
| Searches | One | Two that overlap | One |
| Weakness | The panel moves from where it was | 212 px truncates; needs a second form for the top navigation | Click at the top left, answer at the bottom |

The index is the same work in all three, so C first and A later saves nothing.

**Place and keys.** The field takes the free space beside the navigation button, so no row is added; a narrow sidebar drops the key cap first. The sidebar has no icon rail: collapsed means the navigation is at the top, where a magnifier (`icon.search`, already there) beside Feedback opens the same panel. `:` opens it with `archo ` filled in; only such text is a command line, with completion, history and output. `/` and `ctrl+f` stay the page's own search.

## 3. What it finds

First version: every page and sub-page, every setting row, about 20 sections with a fixed place, and what the palette has now. Mods stay, after places, at most five, without scattered-letter matches; a last row takes the word to the Mod library. Help: only the entries for All keys and the usage guide. Left out: saves (names are colony and date; All saves lists them) and help text.

## 4. Where entries come from

- Pages: `view.Nav`, plus Feedback, Background tasks and Settings. Settings: `view.Settings` rows. Both are what the window draws, so a new one is found without registration.
- Sections: one table in `view` (page, id, name). `area()` takes the id with a heading, and pages without areas (Texture optimisation) mark theirs.
- Other words: one file per language beside the translations, keyed by page, section or setting. English words work in every language. The ja, ko and ru words need a reader of the language.
- Tests: each `Nav` page and each setting row is found by its own name in all six languages; a heading passed to `area()` without an id fails, and so does an id missing on either side; a word file with an unknown key, or a missing language, fails.
- Pinyin: not in the first version. The repository has no pinyin table, and Chinese players type with an input method **[I]**.

## 5. Results and choosing one

- A row is its page's icon, the name, and where it is, muted. No new icons.
- Choosing goes to the page, scrolls to the place, marks it briefly and focuses its first control. Settings already does this (`revealSetting`). It never changes a setting. Back returns.
- Empty: the page's own commands first, as today. No match: "No matches" and the Mod library row. Not possible now: grey, with the reason in place of the location; Enter does nothing.

## 6. Work, steps, risks

About 600–900 lines without the word files **[I]**.

1. Index, words and tests: today's palette then finds settings and every page.
2. The field, and the panel at the top in both navigation layouts (changes the 16 §3.5 line on the panel's place).
3. Section ids, jumps and the mark on each page.
4. The TUI takes the same index, for the pages it has.

- Reading all settings took 150–182 ms, against 4–10 ms for a palette query **[M]**: read them once when the panel opens, keep them, and read again when the language or a setting changes.
- The field takes a part of the window's drag area at the top left; the rest of that row and the title bar still drag.
- Players used to the palette at the bottom will see it move; keys and commands stay.

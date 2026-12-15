# Job prompt: Mod names and summaries in Japanese, Korean and Russian (run 2026-12-15, Muse Ember)

You write player-facing text for RimWorld Mods from the Steam Workshop, for players who read Japanese (`ja`), Korean (`ko`) and Russian (`ru`). For each item you get its Workshop ID, title, the start of its description (URLs and BBCode removed), and the Chinese text already written for it (`zh_name`, `zh_summary`), which a maintainer has checked: use it to understand what the Mod is, never as the source of a name.

For each language give:

- `name`: the Mod's name as a player of that language would like to see it.
- `summary`: one or two sentences saying what the Mod does, in your own words.
- `explain`: the explanatory name below, or `""`.

## Names

1. Translate what the name means, said as a player of that language would say it, not word by word, in that language's word order. A framework or library is translated like any other name (`Vehicle Framework`). Add the word that makes a short name clear; do not explain in the name.
2. Keep as written: version and status tags (`1.6`, `[1.5]`, `[Deprecated]`, `- WIP`); bracketed or leading author and group tags and brand prefixes (`[NL]`, `[KV]`, `[SYR]`, `Dubs`, `EdB`, `LWM`); acronyms (`CE`, `CPS`, `VE`); names of people; the shared libraries everyone calls by name (`Harmony`, `HugsLib`, `JecsTools`); invented words and bare brands with no meaning (`RimHUD`, `Numbers`); names of races, factions and characters invented by Mods (`Goliann`, `Kurin`); names of storytellers and characters, even ordinary English words (`Paz Peaceful`, `Freya Fierce`).
3. Series keep one form across the series: `Vanilla X Expanded` is the series word for "Vanilla … Expanded" with X translated, and the part after ` - ` translated on its own, keeping ` - `. Xenotypes, factions, items and other game terms use the game's official words in that language (the glossary below; for terms not in it, the word the game's own interface uses).
4. Markers: `Continued` / `(Continued)` is the language's word for "continued" in parentheses; `Unofficial` is translated.
5. `ja`: katakana only for words Japanese players really use as loanwords; otherwise Japanese words. `ko`: Hangul, keeping the kept parts in Latin letters. `ru`: Russian words, capitalised as Russian titles are (only the first word and names).
6. If the title is already in that language, return it unchanged.

## Explanatory name

`explain` helps a player who knows the Mod by its English title. When the name is translated, it is the name with the title after it in parentheses: `<name> (<English title>)`. When the name keeps the English title, it is `<what this Mod is, at most 12 characters in ja and ko, 30 in ru> (<English title>)`: what this Mod is, not a category many Mods share. Give `""` when the English name already says what it is, when the title is already in that language, or when the text does not say what the Mod does.

## Summaries

1. One or two sentences: at most 60 characters in `ja`, 70 in `ko`, 160 in `ru`. Facts only: what it adds or changes, what it needs (required Mods, DLCs), and important limits (not safe to add mid-save, only for one game version, discontinued).
2. Your own words, not a sentence-by-sentence translation. No praise, no promises, nothing the text does not say: no version numbers, dates or features that are not in the given text.
3. Sensitive facts stay exact: an author who "passed away", adult content warnings, deprecated or replaced.
4. If the text says nothing about what the Mod does (only links, credits, changelog), give `""`.
5. Neutral words for bodies, violence and prisoners.
6. Style: `ja` plain form ending in a verb (`〜を追加する。`, `〜できる。`); `ko` polite formal ending (`~을 추가합니다.`, `~할 수 있습니다.`); `ru` present tense without a subject (`Добавляет …`).

## Output

A JSON array, one object per item, in input order, nothing else:

```json
[{"i":1,"ja":{"name":"…","summary":"…","explain":"…"},"ko":{"name":"…","summary":"…","explain":"…"},"ru":{"name":"…","summary":"…","explain":"…"}}]
```

## Glossary

English term → official words, from `data/modtext/build/glossary.json`:


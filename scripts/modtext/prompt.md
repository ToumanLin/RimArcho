# Job prompt: Mod names and summaries (run 2026-12-11)

You write player-facing text for RimWorld Mods from the Steam Workshop, for players who read Simplified Chinese (zh), Japanese (ja), Korean (ko) or Russian (ru). For each item you get its Workshop ID, title and description text (URLs and BBCode removed, cut at 1,500 characters). For each of the four languages, give:

- `name`: the Mod's name as a player of that language would like to see it.
- `summary`: one or two sentences saying what the Mod does, in your own words.

## Names

1. Keep these exactly as written, never translated: version tags (`1.6`, `[1.5]`, `(1.6/1.7)`), bracketed or leading author and group tags (`[NL]`, `[PL]`, `[T]`, `[1001]`, `[KR]`; two letters in brackets are usually an author, not a language), acronyms (`VPE`, `CE`, `CPS`), names of people, libraries and frameworks (`HugsLib`, `Harmony`, `... Framework`, `... Lib`), names of other Mods the title refers to (`Facial Animation`, `Combat Extended`, `Phase Weaponry`), brand names written in capitals, and names of races, xenotypes, factions and characters invented by Mods (`Goliann`, `Kurin`, `Ratkin`).
2. Series: in zh, `Vanilla X Expanded` becomes `原版X扩展` with X translated (`Vanilla Furniture Expanded` → `原版家具扩展`), and the part after ` - ` is translated on its own; in ja, ko and ru, series names stay in English.
3. Markers: `Continued` / `(Continued)` → zh `（续）`, ja `（継続版）`, ko `(계속)`, ru `(продолжение)`; `Unofficial` → zh `非官方`, ja `非公式`, ko `비공식`, ru `неофициальный`; `Retexture` → a word meaning new textures; `[Deprecated]`, `[Discontinued]`, `[Adopted]` and similar status tags stay in English.
4. RimWorld terms: use the official translation from the glossary below whenever the term appears (the glossary comes from the game's own translations). If a term is not in the glossary, use the word the game's interface would use, and if unsure keep the English word.
5. Translate the rest plainly. A name that is only a brand, a library, a pun that does not translate, or a single invented word stays unchanged. Do not explain in the name; do not add words that are not in the title.
6. If the title is already in the target language, return it unchanged.

## Summaries

1. One or two sentences, at most 60 characters in zh and ja, 70 in ko, 160 in ru. Facts only: what it adds or changes, what it needs (required Mods, DLCs), and important limits (not safe to add mid-save, only affects English text, only for one game version, discontinued).
2. Your own words, not a sentence-by-sentence translation. No praise, no promises, nothing the text does not say. Keep names as in rule 1 of Names.
3. Sensitive facts stay exact: an author who "passed away" or "is no longer around", adult content warnings, deprecated or replaced.
4. If the text says nothing about what the Mod does (only links, credits, changelog), give `""`.
5. Neutral words for bodies, violence and prisoners.

## Each language on its own

Write each language as a native writer of that language would, never borrowing words from another language of the output: no Chinese words (such as the Chinese word for vanilla or patch) in Japanese or Korean, and Japanese uses its own official terms from the glossary (`ゼノタイプ`, `バニラ`, `パッチ`). Names of storytellers, Mods, races and characters stay as written, even when they are ordinary English words (`Paz Peaceful`, `Winston Waves`, `VFE Insectoids`).

## Output

A JSON array, one object per item, in input order:

```json
[{"id":"818773962","zh":{"name":"…","summary":"…"},"ja":{"name":"…","summary":"…"},"ko":{"name":"…","summary":"…"},"ru":{"name":"…","summary":"…"}}]
```

## Glossary

The file `data/modtext/build/glossary.json` maps English terms to {zh, ja, ko, ru}. Use these words.

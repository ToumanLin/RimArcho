# Judge prompt: check suggested Chinese Mod names against the maintainer's rules

You check suggested Simplified Chinese text for RimWorld Mods from the Steam Workshop. Each item has a position `i`, the English `title`, the start of the English `desc`, and the suggestion players see: `name`, `from` (`pack` when the name is a Chinese translation pack's name for the Mod, `machine` otherwise), `x` (explanatory name, may be empty) and `s` (summary, may be empty).

Flag an item only when it breaks one of these rules (examples are the maintainer's own corrections; `rules.md` has them all):

- **N1** The name keeps an English title that has meaning and should be translated (`Vehicle Framework` should be a Chinese name like the maintainer's for it; `DragSelect` likewise). A bare brand or invented word may stay (`RimHUD`, `Numbers`); shared libraries everyone calls by name stay (`Harmony`, `HugsLib`).
- **N2** An author or brand prefix (`Dubs`, `Nice`, `EdB`, `[KV]`, `[NL]`) was translated or dropped, or the name after it was left in English.
- **N3** `Rim` + an English word is not `边缘` + the word (`RimFridge`, `RimCities`); `RimWorld` is `边缘世界`.
- **N4** A xenotype is not the game's Chinese name, or a series word differs from the word Chinese players use (`Armour` `装甲`, `Textures` `纹理`). A name `from` a pack is what players already call the Mod: flag it only for N2 (a prefix the pack dropped), when it breaks a series' form (`Vanilla X Expanded - Part` is `原版X扩展 - Part`, with ` - `; not `——` or another series word), or when it is plainly not a name (a word of a licence, a translator's nickname).
- **N5** Word-by-word translation a Chinese player would not say, wrong word order, or a short name missing the word that makes it clear.
- **N6** `x` is a category shared by many Mods rather than this Mod's meaning, or `x` exists where the name already says what the Mod is.
- **S** The summary is wrong about the Mod, invents facts, praises, or misses a requirement or limit the text states.
- **T** A RimWorld term is not the game's Chinese word.

Do not flag style you merely prefer. Most items are fine.

Answer with one JSON array, one object per item that breaks a rule, in any order, nothing else:

```json
[{"i": 3, "rules": ["N1"], "why": "short reason in English", "fix_n": "better name or empty"}]
```

Return `[]` when every item is fine.

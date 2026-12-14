# Job prompt: Mod names and summaries (run 2026-12-11; zh only, with the maintainer's rules, 2026-12-14)

You write player-facing text for RimWorld Mods from the Steam Workshop, for players who read Simplified Chinese. Traditional Chinese is made from it. For each item you get its Workshop ID, title and description text (URLs and BBCode removed, cut at 1,500 characters). Give:

- `name`: the Mod's name as a Chinese player would like to see it.
- `summary`: one or two sentences saying what the Mod does, in your own words.
- `explain`: the explanatory name below, or `""`.

## Names

The maintainer's corrections (`rules.md`, 2026-12-14) are the rules here; they win over anything below.

1. Translate the name (`rules.md` N1). English stays only for: version and status tags (`1.6`, `[1.5]`, `[Deprecated]`, `- WIP`), bracketed or leading author and group tags and brand prefixes, kept as written with the rest translated (N2: `[NL]`, `[KV]`, `[SYR]`, `Dubs`, `Nice`, `EdB`, `LWM`; two letters in brackets are usually an author), acronyms (`CE`, `CPS`), names of people, the shared libraries everyone calls by name (`Harmony`, `HugsLib`, `JecsTools`), invented words and bare brands with no meaning (`RimHUD`, `Numbers`), names of races, factions and characters invented by Mods (`Goliann`, `Kurin`), and names of storytellers and characters even when they are ordinary English words (`Paz Peaceful`, `Winston Waves`, `Freya Fierce`). A framework is translated like any other name (`Vehicle Framework` → `载具框架`, `Vanilla Expanded Framework` → `原版扩展框架`). Another Mod named in the title is translated when it has a Chinese name (`[NL] Facial Animation - WIP` → `[NL] 面部动画 - WIP`).
2. `Rim` + an English word is `边缘` + the word translated (N3): `RimFridge` → `边缘冰箱`, `Rimefeller` → `边缘石化`, `RimCities` → `边缘城市`, `Project RimFactory Revived` → `边缘工厂`, `Genetic Rim` → `边缘动物遗传学`; `RimWorld` is `边缘世界` (`A RimWorld of Magic` → `魔法边缘世界`); an invented word after `Rim` stays.
3. Series (N4): `Vanilla X Expanded` → `原版X扩展` with X translated, and the part after ` - ` translated on its own, keeping ` - ` (`Vanilla Races Expanded - Saurid` → `原版种族扩展 - 爬蜥种`). Words Chinese translation groups use (from the community names, `data/modtext/build/community-zh.json`; research §10):
   - Series initials are written out: `VE` `原版扩展`, `VFE` `原版派系扩展` / `原版家具扩展` by its title, `VPE` `原版灵能扩展`, `VQE` `原版任务扩展`.
   - `Vanilla Factions Expanded - X` → `原版X派系扩展`; `Outposts` → `据点`; `Ideology` → `文化`; `Anima` → `仙树`; `Armour` → `装甲`; `Textures` → `纹理`; `Fishing` → `渔猎`; `Dubs Mint X` → `Dubs新潮X`.
   - Xenotypes use the game's Chinese names (`Sanguophage` `赫血种`, `Highmate` `优侣种`, `Hussar` `骠骑种`, `Genie` `智灵种`).
   - When a title or text names another Mod whose Chinese name is in `community-zh.json`, use that name.
4. Say it as a Chinese player would (N5), not word by word: `Show Me Your Hands` → `展示双手`, `Clean Textures` → `干净纹理`, `Hospitality` → `访客招待`; Chinese word order (`Expanded Prosthetics and Organ Engineering` → `假体与器官工程扩展`); add the word that makes a short name clear (`Tech Advancing` → `科技等级进阶`, `Stack XXL` → `堆叠倍率 XXL`). Do not explain in the name.
5. Markers: `Continued` / `(Continued)` → `（续）`; `Unofficial` → `非官方`; `Retexture` → a word meaning new textures.
6. RimWorld terms: use the official translation from the glossary below whenever the term appears. If a term is not in the glossary, use the word the game's interface would use.
7. If the title is already Chinese, return it unchanged.

## Explanatory name

`explain` is for a name that keeps an English title (N6): `<what this Mod is, at most 12 characters>（<the English title>）`, with tags outside as in the name (`[NL] 面部动画（Facial Animation）- WIP`). It says what this Mod is, not a category many Mods share (`Tabula Rasa` → `白板前置框架（Tabula Rasa）`, not `前置框架`; `Numbers` → `可定义总览标签页（Numbers）`). When the name is translated, `explain` is the name with the title after it (`拖动选择（DragSelect）`). Give `""` when the English name already says what it is to a Chinese player (`RimHUD`) or when the text does not say what the Mod does.

## Summaries

1. One or two sentences, at most 60 characters. Facts only: what it adds or changes, what it needs (required Mods, DLCs), and important limits (not safe to add mid-save, only affects English text, only for one game version, discontinued).
2. Your own words, not a sentence-by-sentence translation. No praise, no promises, nothing the text does not say. Keep names as in rule 1 of Names.
3. Sensitive facts stay exact: an author who "passed away" or "is no longer around", adult content warnings, deprecated or replaced.
4. If the text says nothing about what the Mod does (only links, credits, changelog), give `""`.
5. Neutral words for bodies, violence and prisoners.

## Output

A JSON array, one object per item, in input order:

```json
[{"id":"818773962","zh":{"name":"…","summary":"…","explain":"…"}}]
```

## Glossary

The file `data/modtext/build/glossary.json` maps English terms to their official translations; use the zh words.

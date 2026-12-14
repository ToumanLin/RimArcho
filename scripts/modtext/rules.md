# Rules from the maintainer's review (2026-12-14)

The maintainer reviewed the first data on the review page (research §10, phase 2): 136 Mods, 81 marked OK as they were and 53 with a corrected name or explanatory name. No summary was corrected. A third of the corrections (17, drawn at random, `split.json` beside the run) was held out to measure the regenerated data; the rules below come from the other 36 and cite only those. They apply to zh; zh-TW is made from zh.

`prompt.md` carries them as its rules for names; the judge (`judge.md`) checks every entry against them.

## N1. Translate the name; keep English only for what has no meaning

The first data kept the English title for 10 of the 36 (frameworks, one-word titles, titles with `Rim`). The maintainer translated all but those that are a bare brand.

- `Vehicle Framework` → `载具框架`; `DragSelect` → `拖动选择`; `CleaningArea` → `指定清扫区域`; `Rimefeller` → `边缘石化`.
- A framework is translated like any other name (`X Framework` → `X框架`): `Vanilla Expanded Framework` → `原版扩展框架`, `Humanoid Alien Races` → `外星人框架`. Only the shared code libraries everyone calls by name stay (`Harmony`, `HugsLib`, marked OK).
- A bare brand stays: `RimHUD` and `Numbers` kept their names.

## N2. Keep an author's or brand's prefix as written and translate the rest

- `Dubs Bad Hygiene` → `Dubs 卫生与温控`; `Dub's Paint Shop` → `Dubs 着色工具` (the author is written `Dubs`); `Dubs Rimatomics` → `Dubs 边缘核能`.
- `Nice Health Tab` → `Nice 健康页` (not `漂亮的健康页`).
- `[KV] RimFridge` → `[KV] 边缘冰箱`; `[NL] Facial Animation - WIP` → `[NL] 面部动画 - WIP`: the tag and the status stay, the name of the Mod after the tag is translated.

## N3. `Rim` + a word is `边缘` + the word

- `RimFridge` → `边缘冰箱`, `Rimefeller` → `边缘石化`, `RimCities` → `边缘城市`, `Project RimFactory Revived` → `边缘工厂`, `Genetic Rim` → `边缘动物遗传学`, `A RimWorld of Magic` → `魔法边缘世界` (`RimWorld` is `边缘世界`).

## N4. A name Chinese players already use wins

When a Chinese translation pack names the Mod, that name is the name, with N2's prefix kept:

- `Hospitality` → `访客招待` (not `款待`); `NewRatkinPlus` → `鼠族`; `Android tiers` → `智能人形`; `Humanoid Alien Races` → `外星人框架`.
- In a series the pack's word for the series' part is used: `Vanilla Armour Expanded` → `原版装甲扩展` (not `护甲`), `Vanilla Textures Expanded` → `原版纹理扩展` (not `贴图`).
- A series keeps its own form even when the pack writes it otherwise: the pack's `原版异种扩展——爬蜥种` became `原版种族扩展 - 爬蜥种` (series word `种族`, ` - ` kept). The pack's part name is kept.
- Xenotypes use the game's Chinese names, in the series' own form `原版种族扩展 - X`: `- Saurid` → `原版种族扩展 - 爬蜥种`, `- Hussar` → `骠骑种`, `- Sanguophage` → `赫血种`, `- Highmate` → `优侣种`, `- Phytokin` → `光合种`.

## N5. Say it as a Chinese player would, not word by word

- `Show Me Your Hands` → `展示双手` (not `给我看看你的手`); `Clean Textures` → `干净纹理` (not `洁净贴图`).
- Chinese word order: `Expanded Prosthetics and Organ Engineering` → `假体与器官工程扩展`.
- Add the word that makes a short name clear: `Tech Advancing` → `科技等级进阶`, `Stack XXL` → `堆叠倍率 XXL`.

## N6. The explanatory name is that Mod's own meaning, or nothing

The explanatory name (shown when the name keeps an English title) must say what this Mod is, not a category many Mods share; a name that already says it needs none.

- `Tabula Rasa`: `前置框架` → `白板前置框架`; `Numbers`: `殖民者总览表` → `可定义总览标签页`; `Ugh You Got Me`: `社交冲突提前结束` → `重伤结束社交冲突`; `Fortified Features Framework` → `堡垒前置框架`.
- `RimHUD`: removed.
- When the name is translated (N1), the explanatory name is the translated name with the title after it: `拖动选择（DragSelect）`, `载具框架（Vehicle Framework）`, `Dubs 核能发电与能量武器（Dubs Rimatomics）`.

## What the review left alone

- Summaries: none corrected, 81 OK; the summary rules of `prompt.md` stand.
- Series parts after ` - ` were already translated well (`原版家具扩展 - 医疗模块`, `原版派系扩展 - 虫族2`, marked OK).
- Status and version tags (`[DEPRECATED]`, `[1.5]`, `- WIP`) stay as written.

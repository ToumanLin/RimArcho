# Mod names and descriptions in the player's language

> Status: research, 2026-12-11, no product change. Question: should RimArcho show a Mod's name and description in the player's language when the author wrote them only in English (ToDo imp15), as RimCrow does, and how? Answer: yes for names and a short summary, made once per Workshop item and language centrally and published as open data, the name offered as a suggested alias that the player adopts with one click, the summary marked as machine translation. Full description translation stays on the player's machine, on request, through Archo Agent and the player's own model (15 §4.2 already plans it). The central part costs about USD 6 for the first run over the whole Workshop with a small model in batch mode, or about USD 130 with a mid-size one, and cents to a few dollars a week after. The questions for the user are in §8.

## 1. Question

A RimCrow user (2026-12-11) likes that RimCrow puts a Mod's name and description into their language: "many Mods are English only; I'm too lazy to copy them into a translator". RimArcho already has the pieces around it (aliases, Steam's own localized descriptions, translation packs and the translation map, Archo Agent). This report describes what RimCrow does (§2), what RimArcho has (§3), compares where the translation could happen and what it costs (§4), looks at the licence and terms (§5), tests quality on 30 real items (§6), sketches the interface (§7), and recommends (§8).

Languages in scope: Simplified Chinese, Traditional Chinese, Japanese, Korean, Russian (the game languages RimArcho's #46 features serve, plus zh-TW).

## 2. What RimCrow does

Read from the local checkout `RimModManager/` (`c5d0b0c`, 2026-10-22), read only.

**Two separate features.**

- **Workshop detail translation** (`backend/api.py` `workshop_translate_detail`, `backend/translation/service.py`). In RimCrow's Workshop browser, a Workshop item's title and description are sent as one "document" of two segments (`title`, `description`, format `steam_rich_text`) to the AI task `task.translation` with the prompt `translation_general` (`backend/ai/def_entries.py`): translate each segment, keep line breaks, URLs, image tags, Steam/Unity rich text, version numbers, package IDs and file names; do not add promotion or judgements; follow a glossary when one is given; return every required key, titles included. Long documents are split by a token count. The result is stored per item and language in RimCrow's external SQLite database, table `WorkshopOnlineCache`, column `translations` (`{lang: {...}}`), with a hash of the source text so a changed description can be seen. A setting "auto-translate when missing" (off by default: "avoids spending requests by accident") translates on opening an item; otherwise there is a button, and a "retranslate" that forces a new request. Text already in the target language is skipped by a script detector.
- **AI alias and note generation** (`task.mod_alias_generation`, `frontend/src/features/ai/ai-store/modAliasActions.js`, `ModAliasReviewModal.vue`). For selected Mods, the model writes a plain-language alias and a note in the player's language ("like a veteran player explaining to a newcomer; no jargon such as XML or Def"), keeping bracketed metadata such as `[author]` and `(Continued)` unchanged. The player reviews the results in a dialog and applies them as the Mod's alias and note. This is what puts a Mod's name "in the player's language" in the library.

**How it calls the model.** `backend/ai/ai_gateway.py`: the player's own provider, either OpenAI-compatible (OpenAI, DeepSeek, a local LM Studio or Ollama through a base URL), Anthropic or Gemini. A key is required except for a custom OpenAI-compatible base URL. Nothing is central: every player pays for and waits for their own requests, and every player translates the same popular Mods again.

**Cost to the player.** One Workshop item with a 2,500-character description is roughly 700 input and 700 to 1,000 output tokens per language (§4.1); at mid-size model prices (USD 2 / 10 per million tokens) that is about USD 0.01 an item, a few dollars for a whole 500-Mod list; with a small model a fraction of a cent. The real cost is the setup (an account and a key, which most players do not have) and the wait of several seconds per item.

**What carries over to RimArcho.** RimArcho's import from RimCrow already brings aliases and notes over (CHANGELOG, Import page), so AI aliases a player made in RimCrow arrive as ordinary aliases.

## 3. What RimArcho already has

| Piece | Where | What it gives here |
|---|---|---|
| Aliases | details "alias", row menu (#23); a pencil marks aliased rows, the original name stays in details and on hover | the place a translated name goes, by the player's choice |
| Steam's own localized title and description | `internal/app/describelang.go`: the Workshop page with `&l=<steam lang>` (GetPublishedFileDetails ignores language), cached as `cache/workshop/<id>.<lang>.json` | the author's own translation, which always beats a machine one; few authors write one |
| Translation packs and the translation map | `internal/app/langmap.go`, `rimarcho-translationmap` (CC0, weekly GitHub Action from RimSort's steamDB, copy in Archo Monitor) | the publishing pattern to copy: a central job, a data file, download from GitHub or Monitor; and a source of community naming (§6.3) |
| Archo Agent | 15 (off in 1.1): Pi with the player's own key or a local Claude Code / Codex; consent per kind of content (§3.2: "Mod names and descriptions" is a category); one-click tasks include translation, "labelled, never changing About.xml or aliases" (§4.2) | the per-player path for full descriptions |
| Auto tags Layer 3 plan | `2026-12-11_auto-mod-tags.md` §6 | the same central batch job could carry names and summaries |
| zh-TW conversion | OpenCC `s2twp` plus Taiwan-term replacements and overrides (`D:\RimArcho-test\day-1210\zh-tw\work\conv.py`, used for RimArcho's own zh-TW) | zh-TW names and summaries can be converted from zh instead of a second model call |

## 4. Options and cost

### 4.1 Size of the text

Measured on RimArcho's own Workshop cache (1,662 Mods, `%APPDATA%\RimArcho\cache\workshop`, read only): a description is on average 2,503 characters (median of all items 1,794, 90th percentile 5,798, Steam's limit 8,000); after removing URLs and BBCode, 1,676 characters, two thirds of it. 97 of 1,662 (6%) have under 200 characters of text. Titles average 24 characters. 74 of 1,768 items were already CJK. Many Vanilla Expanded descriptions are mostly images, whose text no translation reaches.

Token assumptions (English about 4 characters per token; CJK and Cyrillic output 1.2 to 1.6 times the English token count): per Mod, description text about 450 input tokens; a full translation about 500 output tokens for zh and zh-TW, 600 for ja and ko, 700 for ru, so 2,900 for five languages; a name about 15 output tokens per language; a summary of one or two sentences about 100. ~40,000 Mods on the Workshop (steamDB: 36,604 typed `Mod` plus part of the 2,965 untyped).

| Scope (5 languages, ~40,000 Mods) | Input tokens | Output tokens |
|---|---|---|
| A. Names only (title plus the first 300 characters for context, 50 Mods per request) | ~6 M | ~4 M |
| B. Names plus a 1–2 sentence summary | ~18 M | ~22 M |
| C. Full description, one request per language | ~90 M | ~116 M |

### 4.2 Money

Prices per million tokens, input / output, as published when I looked (2026-12-10). Claude prices from Anthropic's model table (cached 2026-11-03), Batch API half price; DeepSeek from `api-docs.deepseek.com/quick_start/pricing` (off-peak is half, and a batch job can run off-peak); Gemini 3.5 Flash-Lite batch from Google's Vertex AI pricing page as quoted by search results, not checked on the page itself.

| Model (mode) | in / out | A | B | C | Weekly refresh of C (~1,000 changed items) |
|---|---|---|---|---|---|
| Claude Haiku 5.5 (batch) | 0.05 / 0.25 | ~USD 1 | ~USD 6 | ~USD 34 | ~USD 1 |
| DeepSeek V4.1 Flash (off-peak) | 0.15 / 0.60 | ~USD 3 | ~USD 16 | ~USD 83 | ~USD 2 |
| Gemini 3.5 Flash-Lite (batch) | 0.15 / 1.25 | ~USD 6 | ~USD 30 | ~USD 160 | ~USD 4 |
| Claude Sonnet 5.5 (batch) | 1.00 / 5.00 | ~USD 26 | ~USD 128 | ~USD 670 | ~USD 17 |

Thinking tokens, retries and the glossary in the prompt add perhaps 20 to 50%; prompt caching takes most of the glossary cost back. Translating zh-TW from zh by conversion removes a fifth of the output. No model was called for these estimates.

**Refresh.** In the 11,090-item library sample of the auto-tags study, 47 items were created and 881 updated in 7 days; scaled to the Workshop that is about 170 new and 3,200 updated items a week. Most updates do not change the description; a hash of the title and description text decides what is redone, so a weekly run is a few hundred to a thousand items, 1 to 3% of the first run.

### 4.3 Comparison

| | (a) Per player, own key or Archo Agent | (b) Central batch, published as data | (c) Hybrid: (b) for names and summaries, (a) for full descriptions on request |
|---|---|---|---|
| Cost | the player's: ~USD 0.01 per item with a mid-size model, near zero with a small one; every player pays for the same popular Mods | the project's: §4.2, once, then a little each week | (b)'s names-and-summaries column; (a) only when asked |
| Who can use it | only players with a key or a local agent (a minority) | everyone, with no setup | everyone for names and summaries |
| Privacy | the Mod's public text goes to the player's model provider, after consent (15 §3.2); nothing from the player reaches the project | nothing leaves the player's machine: the file is downloaded like the translation map, the same for everyone | as (b), plus (a)'s consent for full text |
| Offline | no | yes, from the last downloaded file (and the copy in Archo Monitor) | names and summaries yes |
| Quality control | none: each player sees whatever their model wrote; no way to correct it for everyone | one glossary, one series dictionary, automatic checks, hand-checked samples, corrections that win, reports that fix it for everyone | as (b) for what most players see |
| New Mods | immediate | the next run: up to a week, or a day with a daily run for new items (~25 a day) | names after the next run; full text immediate for those who ask |
| Licence | private use of text the player received; nothing republished | republishing derived text of the authors': §5 | (b)'s risk limited to names and summaries |

## 5. Licence and terms

I am not a lawyer; this is a reading of the documents, for the user's decision.

**Steam Subscriber Agreement** (`store.steampowered.com/subscriber_agreement`, read 2026-12-10).

- §6.A: a contributor licenses their User Generated Content to Valve and its affiliates (use, reproduce, translate, distribute...) "for the purpose of the operation, distribution, incorporation as part of and promotion of the Steam service". The licence goes to Valve, not to other users or tools.
- §6.B: subscribers who receive a Workshop contribution have "the same rights to use" it as any other subscription, under the same restrictions.
- §2.A: subscriptions are for "personal, non-commercial use"; §2.G: without Valve's written consent a subscriber may not "copy, reproduce, publish, distribute, translate" Content and Services, in whole or in part.

So the agreement gives a third party no right to republish a translation of a Workshop description; the author's copyright in their description is untouched, and a full translation is a derivative work of it. A player translating a description on their own machine for themselves is the private use the agreement allows; RimCrow's design and option (a) stay there.

**Steam Web API Terms of Use** (`steamcommunity.com/dev/apiterms`): Steam data may be distributed "to end users for their personal use via your Application", the licence is "personal to you and specific to your Application", 100,000 calls a day. Fetching 40,000 descriptions is 400 batched calls; publishing derived text as a public data file for any tool is wider than "via your Application".

**What is safe, in decreasing order.**

1. **Names.** Titles are short identifiers; RimSort's steamDB (CC0) and `rimarcho-translationmap` already republish Workshop titles, and a translated title does the same job. Low risk.
2. **A short summary in our own words** of what the Mod does (one or two sentences, facts only: adds X, changes Y, needs Z). Facts are not protected; a short summary is not a translation of the text. Low to moderate risk; keep it short, never sentence-by-sentence.
3. **A full translated description**, republished: a derivative of the author's text without a licence. Do not publish it centrally.

**Mitigations for 1 and 2.** Every entry links back to the Workshop page (RimArcho already shows it); the file says its text is machine-made and not the author's; an author can opt out (an issue, or a line in an opt-out list the job reads; the README says how), and the job drops items that are removed or hidden on Steam; the published file carries IDs, names and summaries only, no description text. The data repository's licence should not claim CC0 for the summaries without thought: CC0 suits our own facts, while names belong to their authors as names.

**Mainland China.** China's rules for generative AI content include a labelling duty for AI-generated text (Measures for Labeling AI-Generated Synthetic Content, in force since 2025-09-01). The "machine translation" marker (§7) is that label; whether serving the file through the mainland ingress needs more is a question for the filing (17 §2.2), not for this feature.

## 6. Quality: a 30-item test

### 6.1 Method

30 English Mods drawn at random (`random.seed(1211)`) from RimArcho's Workshop cache (public Workshop text: English, tag `Mod`, at least 200 characters of description). I translated each name and wrote a one-line summary in zh and ja myself, without a glossary, then went through the results against what I know of the game's official terms and the community's usage. That is roughly what a strong model does with RimCrow's prompt. The summaries quote Mod text and stay outside the repository (`D:\RimArcho-test\day-1211\mod-translate\sample30-translations.md`); the names are below. No API was called.

### 6.2 Names

| Workshop ID | Name | zh | ja | Note |
|---|---|---|---|---|
| 3266494262 | Multi-Reinstall | `批量重新安装` | `一括再設置` | official term for reinstall |
| 3779284077 | Path Avoid (1.6/1.7) | `路径回避 (1.6/1.7)` | `経路回避 (1.6/1.7)` | version tag verbatim |
| 3578462306 | Consistent Text | `统一文本` | `テキスト統一` | changes English text only: the summary must say so |
| 3549739420 | Stockpile Ranking - Continued | `储存区优先级排序（续）` | `備蓄区域ランキング（継続版）` | "Continued"; the description mentions the author's death |
| 3731047035 | Goliann Facial Animation | `Goliann 面部动画` | `Goliann フェイシャルアニメーション` | xenotype name and another Mod's name |
| 3215569151 | Vanilla Storytellers Expanded - Winston Waves | `原版叙事者扩展 - Winston Waves` | unchanged | series name; storyteller name stays |
| 3328573858 | Phase Weaponry - Revert Man in Black Change | `Phase Weaponry - 撤销对“黑衣人”的改动` | `Phase Weaponry - 「黒衣の男」変更を元に戻す` | parent Mod's name stays; game term |
| 3833016652 | SQUISHY Ranged | `SQUISHY 远程` | `SQUISHY 遠隔` | literal says nothing; an explanatory name would help |
| 2608762624 | Vanilla Furniture Expanded - Architect | `原版家具扩展 - 建筑` | unchanged | "Architect" is the build menu, not a person |
| 2816938779 | Vanilla Textures Expanded - [NL] Facial Animation | `原版材质扩展 - [NL] Facial Animation` | unchanged | `[NL]` is the author, not Dutch |
| 3678214467 | Skipdoor Menu | `传送门菜单` | `スキップドア・メニュー` | Anomaly term: my zh is a guess |
| 3347026598 | FirefliesTwo | `萤火虫 2` | `ホタル 2` | CamelCase; "Two" is a version |
| 2801160906 | Vanilla Genetics Expanded | `原版基因扩展` | unchanged | series name |
| 1742151109 | Quick Stockpile Creation | `快速创建储存区` | `備蓄区域のクイック作成` | official term for stockpile |
| 3397035499 | Medieval Adventures: Implants | `中世纪冒险：植入物` | `中世の冒険：インプラント` | series name before the colon |
| 3212476920 | Linkables Info Expanded | `可连接设施信息扩展` | `連結設備の情報拡張` | game concept: my terms are guesses |
| 3451325196 | Laser Weapons: Re-Examined | `激光武器：再审视` | `レーザー兵器：再検討` | wordplay reads oddly when literal |
| 3825963278 | Morton's Body Hair (Not Tattoos) | `Morton 的体毛（非纹身）` | `Morton の体毛（タトゥーではない）` | author's name in the possessive |
| 2889112010 | [1001] Unofficial Vanilla Outposts Expanded Expanded: Trading (Continued) | `[1001] 非官方 Vanilla Outposts Expanded 扩展：贸易（续）` | `[1001] 非公式 Vanilla Outposts Expanded 拡張：交易（継続版）` | group tag, doubled "Expanded", four markers |
| 3786057800 | [PL] Pumpkin Female Body for Xenotypes | `[PL] Pumpkin 异种女性身体` | `[PL] Pumpkin ゼノタイプ用女性ボディ` | `[PL]` and "Pumpkin" are the author (Pumpkinlass) |
| 3268299107 | Mech Work Tab | `机械体工作标签页` | `メカノイド作業タブ` | official terms |
| 3400246558 | Vanilla Skills Expanded | `原版技能扩展` | unchanged | "no longer around" must not become "died" |
| 3218690663 | Show Mod Updates | `显示 Mod 更新` | `Mod 更新の表示` | |
| 2974541112 | CPS: Compact Pawn Storage | `CPS：紧凑型角色收纳` | `CPS：コンパクト・ポーン収容` | "pawn" has no settled zh word |
| 3547866455 | Improved Map Search | `改进地图搜索` | `マップ検索の改善` | |
| 2878200208 | [T] MoreFloors | `[T] 更多地板` | unchanged | author tag; CamelCase |
| 3531523881 | Loft Bed (Continued) | `阁楼床（续）` | `ロフトベッド（継続版）` | |
| 818773962 | HugsLib | unchanged | unchanged | library names never translate |
| 2921021769 | TV is Educational | `电视有教育意义` | `テレビは教育的` | medical game term in the description |
| 3785184597 | VPE - Pyromancer | `VPE - 火焰术士` | `VPE - パイロマンサー` | series acronym; VPE's own zh pack has the official path names |

### 6.3 What the sample shows

- **A literal translation is fine for about half the names** (16 of 30 in zh: Multi-Reinstall, Quick Stockpile Creation, Mech Work Tab, Show Mod Updates…). These are the ones a player gains most from.
- **11 of 30 carry a series name, a parent Mod's name or an author/group tag** (`[NL]`, `[PL]`, `[T]`, `[1001]`, Vanilla … Expanded, VPE, Facial Animation, Phase Weaponry). Two of the four bracket tags look like language codes and are not; "Pumpkin" is the author. A model that translates the whole string breaks them, and the translation map's own rules had to learn the same lesson (`jp.`, `cn.`, `[KR]`). The job must keep brackets and known series names, from a series dictionary (Vanilla … Expanded → `原版…扩展` in zh by community habit, unchanged in ja).
- **About a dozen of the 30 need the game's official word** (reinstall, stockpile, pawn, mechanoid, work tab, Man in Black, skipdoor, linkable facilities, Architect menu, paralytic abasia, psycasts). I was unsure of two of them, and "Architect" invites a wrong `建筑师`. A glossary taken from the game's own Languages folders (Core and DLCs ship them) at build time fixes most; it is Ludeon's text, so it stays an input of the job and is not published.
- **Some names should not change at all**: libraries and frameworks (HugsLib), brands (SQUISHY), and in Japanese most series names, which Japanese players use in English. Where the literal name says nothing (SQUISHY Ranged, Laser Weapons: Re-Examined), a short explanatory name in RimCrow's style (`SQUISHY 射击后坐动画`) helps more than a translation; that is an alias suggestion, not a translation.
- **The Chinese community keeps English names.** 12 of the 30 have a Chinese translation pack, and all 12 pack titles keep the Mod's English name (`HugsLib zh-pack`, `Mech Work Tab（简中汉化）`, `Vanilla Skills Expanded - 简&繁中文汉化包`). Players search and talk by the English name. A translated name should therefore be an addition the player chooses, shown beside the original, never a replacement; and the library filter should find a Mod by either.
- **Summaries need care in a few places**: a Mod that only changes English text (Consistent Text) reads as useful to a Chinese player unless the summary says "English text only"; an author's death (Stockpile Ranking) and "no longer around" (Vanilla Skills Expanded) must not be blurred or swapped; body-texture content (`[PL] Pumpkin …`) needs neutral words.
- **Descriptions carry their meaning in images** for big series (Vanilla Expanded): the text is a changelog link and credits. A summary from the text alone is thin there; the Mod's own About.xml description, or the auto-tags facts, can fill it.

**Automatic checks the job can run on every entry**: every bracketed part, version number, acronym and known series name of the original is still present; no source-language word left in a CJK name except kept names; length ratio within bounds; target script present (Cyrillic for ru, Hangul for ko); the name differs from the original or is on the keep list; summaries under a length cap. A failed check drops the entry rather than publishing it.

## 7. Interface sketch

No new icons; RimArcho's existing alias pencil, tag chip and band styles; text on hover, not on the face (16 §7, visuals first). Shown only when the game language is one of the five and the entry exists; English players see nothing new.

- **Suggested name.** In details, under the title where an alias would appear, a faint chip with the suggested name and the alias pencil. Click: it becomes the alias (one undo step), the chip disappears, and the pencil on the row appears as for any alias. Hover: "suggested name · machine translation". Nothing changes in the row before the player clicks. A Mod with an alias shows no chip.
- **Many at once.** In the library and list editor, selection menu "use suggested names" (only when the selection has suggestions; one undo step; Mods with an alias are skipped). Never automatic.
- **Search.** The filter matches the suggested name too, even when not adopted, so typing `储存区` finds the stockpile Mods. The row shows the English name; the match is explained on hover.
- **Summary.** Above the description, one block with the existing left band and a small tag chip "machine translation". The original description stays below. When Steam has the author's own localized description (describelang), that is shown instead and the summary is not.
- **Full translation.** A "translate" action next to the summary when Archo Agent is set up (15 §4.2: labelled, cached locally, after the consent of 15 §3.2); without Archo Agent the action is not shown.
- **Report a bad translation.** In the chip's and the block's right-click menu: "report translation". It sends the Workshop ID, language, the shown text and an optional correction through the existing feedback relay; a correction accepted into the data repository's overrides file wins over the model for everyone.
- **Turning it off.** Settings: "suggested names and summaries" (on / off), and the file is not downloaded when off.
- **Agents.** `archo describe` and the MCP Mod details gain `suggested_name` and `summary` fields, labelled machine translation; `set_alias` already adopts a name.

## 8. Recommendation and questions

**Recommendation.** Build option (c).

1. A central job, run where `rimarcho-translationmap` is built (a GitHub Action with an API key secret) or on rimserve: for each Workshop Mod, a name and a 1–2 sentence summary in zh, ja, ko and ru, with zh-TW converted from zh; brackets, versions and series names kept; a glossary from the game's own translations; the automatic checks of §6.3; an overrides file that wins. Weekly, redoing only items whose text hash changed; new items daily if cheap enough.
2. Published as `modtext.json` (IDs, names, summaries, source hash, model and date; no description text), downloaded like the translation map and copied into Archo Monitor for players who cannot reach GitHub.
3. In RimArcho, the chip, the summary block, search and the report action of §7.
4. Full descriptions only through Archo Agent with the player's own model, on request.
5. Before the first full run: a paid pilot of 200 items × 5 languages on two models (about USD 2), checked by hand for zh and by native readers for ja, ko and ru, to pick the model.

**Questions for the user.**

1. **Scope**: names and short summaries centrally, full descriptions only per player (as recommended), or also full descriptions centrally despite §5?
2. **Model and money**: the project pays roughly USD 6 (small model) to USD 130 (mid-size) for the first run and up to a few dollars a week. Which budget, and may I spend about USD 2 on the pilot of step 5?
3. **Where it runs and lives**: a new data repository (`rimarcho-modtext`) built by a GitHub Action, the translation map's repository, or rimserve (cebarks' service, not deployed)?
4. **Default**: suggestions shown to every player whose game language is zh, zh-TW, ja, ko or ru, or off until turned on?
5. **Reviewers**: who checks ja, ko and ru samples? I can check zh and, less reliably, ja.
6. **Explanatory names**: when the literal name says nothing (SQUISHY Ranged), suggest an explanatory name in RimCrow's style, or only translations?
7. **Licence and opt-out**: is names plus short summaries, with link-back, a machine-translation label and an author opt-out, acceptable to you; and what licence should the file carry?

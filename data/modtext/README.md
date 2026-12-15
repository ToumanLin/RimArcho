# Suggested Mod names and summaries

Chinese, Japanese, Korean and Russian names and short summaries of English-language RimWorld Workshop Mods, for RimArcho's "suggested names and summaries" (off by default; spec 07 §6.1, research `docs/research/2026-12-11_mod-text-translation.md`). A name is the one a Chinese translation pack uses for the Mod where there is one, else a machine translation; summaries are machine translations. Japanese, Korean and Russian are made from the English text and the Chinese entry; their suggested name keeps the English title in parentheses, since those players mostly use it.

## Files

| File | What |
|---|---|
| `zh.json`, `zh-TW.json` | One language each: `{"version":1,"lang":…,"model":…,"date":…,"mods":{"<Workshop ID>":{"n":…,"s":…,"x":…,"c":…,"cg":…,"cp":…}}}`, one Mod per line, sorted by ID. `n` the translated title, `s` a one- or two-sentence summary (absent when the description says nothing), `x` an explanatory name where the translated title says nothing (a brand), `c` the community name: what a Chinese translation pack calls the Mod, `cg` its translation group (absent when the pack names none) and `cp` the pack's Workshop ID. zh-TW is made from zh with OpenCC. |
| `build/community-zh.json` | The community names (`scripts/modtext/community.py`): Workshop ID → name, group, pack. Only packs that translate one Mod give names. |
| `sources.json` | Workshop ID → hash of the title and description the entry was made from. The weekly increment redoes only Mods whose hash changed. |
| `overrides.json` | Corrections accepted from players; they win over the model. |
| `optout.txt` | Workshop IDs whose authors asked to be left out. |
| `build/glossary.json` | Official game terms (from RimWorld's own language files) the prompts use. |
| `build/zhtw-post.json` | Taiwan wording applied after OpenCC `s2twp` when zh-TW is made from zh. |

The machine text is made by Claude Sonnet from each Mod's public Workshop title and description (`scripts/modtext`, weekly). No description text is stored here.

## How RimArcho gets it

Nothing is downloaded while the setting is off. When a player turns it on, RimArcho downloads the one file of the game's language (`https://raw.githubusercontent.com/ToumanLin/RimArcho/master/data/modtext/<lang>.json`, about 4.8 MB) into `<home>/cache/modtext.<lang>.json`, and fetches it again with the weekly community data update. `archo config set modtext.file <path>` reads a local file instead.

## Licence and credit

- Community names belong to the translation groups and pack authors who chose them. Each one is listed with its pack (`cp`) and group (`cg`), and RimArcho shows that credit beside the name with a link to the pack. Thank you to 边缘汉化组 and every Chinese translation pack author. A group or pack author who does not want its names listed: open an issue on `ToumanLin/RimArcho` naming the group, the pack or the Mods, and the next weekly run drops them (`group:<name>` or `pack:<Workshop ID>` lines in `optout.txt`).
- The summaries, translations and explanatory names: [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), attribution "RimArcho modtext".
- Mod names belong to their authors; a translated name is offered only as a name to find the Mod by.
- Every summary, machine name and explanatory name is a machine translation, not the author's words. RimArcho labels it so, and links each Mod to its Workshop page (`https://steamcommunity.com/sharedfiles/filedetails/?id=<id>`).

## Authors: opting out

To have your Mod left out, open an issue on `ToumanLin/RimArcho` with its Workshop ID, or a pull request adding the ID to `optout.txt`. The next weekly run drops it from every language. Mods removed or hidden on Steam are dropped the same way.

## Players: corrections

In RimArcho, right-click a suggested name, or use the flag on a summary: it opens Feedback's translation fix with the Mod's ID, language and text. An accepted correction goes into `overrides.json`.

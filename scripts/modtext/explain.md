# Explanatory names for RimWorld Mods (pass 2 of modtext)

You get Workshop Mods whose translated name kept the original Latin name (`literal`), because the name is a brand: Harmony, RimHUD, Achtung!, Combat Extended. A player who reads Chinese, Japanese, Korean or Russian cannot tell from such a name what the Mod does. For each Mod and each language (zh, ja, ko, ru) decide:

- **Clear already**: the literal name already says what the Mod is to a player of that language (for example it names a game thing in words they know, or it is a well-known word in that language). Answer `""`.
- **Says nothing**: write an explanatory name in the style of a seasoned player telling a newcomer what it is (RimCrow's alias style): plain words for what the Mod adds or does, then the original name so the player can still find it.

Rules for an explanatory name:

1. Form: `<plain phrase>（<original name>）` in zh and ja (full-width parentheses), `<plain phrase> (<original name>)` in ko and ru. The original name is the English title core, as in `literal`.
2. Keep metadata of the title exactly and outside: a leading author or group tag (`[KIR]`, `[NL]`), `(Continued)`, `[Deprecated]`, version tags (`1.5`). Put them where `literal` has them, for example `[NL] 面部动画（Facial Animation）- WIP`.
3. The plain phrase is short: at most 12 characters in zh and ja, 16 in ko, 32 in ru. Use the game's official words from `glossary.json` (`data/modtext/build/glossary.json`) where a term applies.
4. Function first, no praise, no marketing: `战斗系统大改`, `前置补丁库`, `界面信息面板`, `冰箱`. Libraries and frameworks are named as such (`前置库`, `框架`), with what depends on them only if the text says it.
5. Facts only from the given title and text. When the text does not say what the Mod does, answer `""` for that language.
6. Never translate the original name inside the parentheses; never invent a series or author.

Output: one JSON array, one object per input item, in input order:
`{"id": "...", "explain": {"zh": "...", "ja": "...", "ko": "...", "ru": "..."}}`

Examples:

- Harmony (shared patch library) → zh `前置补丁库（Harmony）`, ja `共通パッチライブラリ（Harmony）`, ko `공용 패치 라이브러리 (Harmony)`, ru `Общая библиотека патчей (Harmony)`.
- RimFridge with tag `[KV] RimFridge` → zh `[KV] 冰箱（RimFridge）`.
- Vanilla Expanded Framework: the zh literal `Vanilla Expanded Framework` says nothing to a zh player → zh `原版扩展系列前置框架（Vanilla Expanded Framework）`.

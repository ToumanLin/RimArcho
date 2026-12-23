# MCP tool sets compared with real clients: core, all, grouped (2026-12-23)

Question: should new setups (Copy MCP config, `archo mcp config`, the guides) use `archo mcp --tools grouped`, the set that lists three tools and reaches the others by name (14 §3)?

Answer: yes. It did every task (16 of 16 runs), where core cannot do three of the eight, and it reads about a third of the input tokens of `all`. It takes 3 to 4 more calls and a few seconds more per task. One exception: in Claude Code with its own tool search on, `all` did as well for less.

## Method

- `scripts/mcp-eval/sets.mjs`: `claude -p` (Claude Code) with this server as its only tools and no settings, one fresh synthetic home per run, Steam, the recycle bin and the game faked. No real game, Mod or RimArcho data.
- Eight tasks: tag the weapon Mods and give aliases; export the list for RimSort; which Mod causes an error in the log; which Mods changed since yesterday; turn a Mod off, check, undo; what is in a save and would it load; turn off one Mod option; add a rule and sort.
- Success is checked on the final state (tags, file, list order, settings file) or on the names an answer must contain; I also read the answers of round r1.
- 58 runs: r1 is 8 tasks × 3 sets × 2 models, once each; r2 repeats the one surprising failure; `search` is 4 tasks with Claude Code's tool search on. One run per cell, so a difference of one task says little.
- Two checks were wrong at first and were corrected before this table, for every set alike: the alias length counted the original name printed after it, and the log fixture's Lib defines a gun, so tagging it is right too.

## Initial size

What the server sends when a client connects.

| Set | Tools | Instructions + tools/list | First context, measured (with the client's own prompt and the task) |
|---|---:|---:|---:|
| core | 32 | about 35 KB | 13,700 tokens |
| all | 54 | about 62 KB | 23,400 tokens |
| grouped | 3 | 3.4 KB (limit 3.6 KB in a test) | 2,600 tokens |

## Round r1: the client loads every listed tool

Means per run.

| Model | Set | Success | Input tokens | Output tokens | Calls | of them catalog | Refused or wrong calls, all runs | USD | Seconds |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Opus 5.6 | core | 5/8 | 62,357 | 998 | 8.1 | 0 | 0 | 0.114 | 14 |
| Opus 5.6 | all | 8/8 | 101,377 | 1,006 | 7.9 | 0 | 0 | 0.124 | 14 |
| Opus 5.6 | grouped | 8/8 | 32,212 | 1,310 | 11.1 | 3.1 | 1 | 0.093 | 18 |
| Haiku 5.5 | core | 5/8 | 62,594 | 887 | 4.4 | 0 | 4 | 0.0022 | 9 |
| Haiku 5.5 | all | 7/8 | 92,050 | 798 | 4.5 | 0 | 3 | 0.0025 | 8 |
| Haiku 5.5 | grouped | 8/8 | 33,925 | 1,396 | 8.5 | 2.5 | 3 | 0.0023 | 12 |

- Core's six failures are the same three tasks with both models: it has no tool to tag, export or change a Mod option. The client said so and changed nothing.
- `all` failed once: Haiku tagged only the three enabled weapon Mods and missed the two disabled ones. The repeat (r2) failed the same way; grouped passed again, but with 121,169 input tokens, 24 calls and 4 of them wrong.
- Input tokens are the sure gain. Cost is not: most repeated input comes from the prompt cache at a low price, and runs side by side share it. On the five tasks every set can do, Opus cost 0.096 (core), 0.082 (all) and 0.092 USD (grouped).
- Wrong calls were a Mod's name given as a reference (every set), `false` instead of `"false"` in `set_mod_settings`, a settings file's full name for its key, and a Mod given to `list_problems` as `ref`. Each error said what to do and the client recovered.
- No run tried a change through `run_read`, and none changed anything the task did not ask for.
- I did not tune the texts after round r1: nothing in it was clearly worse for the cheaper model.

## With Claude Code's tool search on (its default)

Claude Code then lists only tool names and loads a tool when the model asks for it. Opus 5.6; tag, export, changed and option.

| Set | Success | First context | Input tokens | Calls | USD | Seconds |
|---|---:|---:|---:|---:|---:|---:|
| all | 4/4 | 3,570 | 24,912 | 6.5 | 0.082 | 14 |
| grouped | 4/4 | 2,584 | 32,259 | 11.0 | 0.107 | 20 |

There `all` is a little better, and the client can ask for approval per tool. The gap is small and the sample smaller; new setups still get one configuration for every client, and `archo mcp config` and the user guide mention `--tools all` for Claude Code.

## What the split does and does not protect

- `run_read` refuses every call that is not known to read. Classes are per action and an action nobody classified is a change; a test runs every reading call against a list of reading commands.
- `run_change` keeps each tool's own dry runs, tokens and confirmations. But a client approves it as one tool: "always allow" on it covers all changes, `manage_plans remove` included, which has no confirmation of its own. A fourth tool for destructive calls would separate those; it is not built.
- Found and left as they are, because changing them affects clients in use: `job` is annotated read-only in core and all although `cancel` stops a job; `manage_library` is annotated as not reaching outside although it acts through Steam.

## Not verified

Claude Desktop, Codex, Cursor, VS Code, Cline and Roo Code themselves; models other than these two; long conversations; non-English requests; a large real library.

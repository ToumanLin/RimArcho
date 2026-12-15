package mcp

// What a client sees when it connects (14 §3): short Instructions and one short
// description per tool, enough to pick the right tool. The full references, the diagnosis
// workflow and the error-kind checklist are guide topics (internal/cmds/guide*.go), read
// when needed. TestInitialContextBudget keeps this small.

// Instructions is sent to the client at initialisation.
const Instructions = `RimArcho knows one RimWorld installation: every mod instance, the plans (named mod lists; one is current), Defs, simulated Patches, Harmony patches, Player.log error clusters and decompiled C#. Tools return outline text; its references (#id, L#id, pkg:, ws:, def:Type/name, p:<hex>, log:E<n>, r:<n>, pattern:<id>) pass straight to other tools. Results cap at 24 KB: narrow with mod=, target=, a cluster or a pattern instead of all=true.
Start with status. For a game error or crash, read guide topic=diagnose before concluding: it says how to classify the error, which tool gives which evidence and how to report. In short: analyze_log (text= for a pasted log), then analyze_log cluster=E<n>; a patcher or a mentioned mod is not the cause without further evidence, and with no source the cause is undecided.
Editing tools act on the current plan and never touch the game until save_loadout or launch_game. Never edit Workshop files in place: pin_mod first, edit the copy, then test_run it. Rebuild code with dotnet build only, never csc (guide topic=rebuild).
Tools marked destructive (save_loadout, launch_game, manage_plans, manage_packs, resolve_identity, manage_hidden, manage_library, manage_subscriptions, manage_textures, manage_saves, repair_links, maintenance, publish_mod) write game or mod files, start the game or are hard to undo: show the dry run where there is one and ask the player before the real call.
The player's management tools (packs, subscriptions, library actions, textures, looks, memory estimate, maintenance, identity, hidden mods, links, player data, save actions, publishing, uninstall preview) are served only by archo mcp --tools all; otherwise use the archo CLI (guide topic=<tool name> gives the command).
guide topic=<tool name> gives a tool's full reference (every action, parameter details, an example call and output); guide alone lists the other topics: errors (kinds the workflow does not cover), plans, words (interface names, for talking to the player).`

const descGuide = `Read-only help: a tool's full reference (topic=<tool name>: every action, parameter details, an example call and output) or a workflow (diagnose, errors, plans, rebuild, words). No topic lists them.`

const descStatus = `Overview of the current environment: game version, mods per source, the current plan and how it differs from the game's list, whether a game runs, problem counts, pending updates. Call first in a session. show=envs|folders|settings|data|db|cache gives one read-only page of RimArcho's setup instead.`

const descModSettings = `Mod options, read only. No ref: the current list's Mods that have settings (window title, file, or defaults when there is none yet). ref: what one Mod's files and HugsLib packs store, with window labels and HugsLib defaults from Archo Monitor. files: the Config folder's files and where each stands.`

const descModSettingsSet = `With the game closed: change simple values (on/off, numbers, text, a HugsLib choice; reset = default); action=recycle|reset|copy_from|apply: recycle files, copy from a Game Config, apply a list's (dry_run first, ask).`

const descFind = `Find mods by name, packageId, author, workshop id or folder (query), or list them (no query; active=true: enabled mods in load order). A packageId can match several copies: each candidate is listed with its ref. Next: get_mod.`

const descMod = `Everything about one mod instance: enabled state and position, lineage (other copies), declared dependencies / load order / incompatibilities, content counts, its problems, its path. Refs: #<id>, L#<id>, pkg:<packageId>, ws:<workshopId>; an ambiguous ref returns the candidates.`

const descDescribe = `A mod's description from About.xml and its Steam Workshop page (fetched on demand, cached). Use it to learn what a mod does before suggesting it.`

const descDef = `Who defines a Def (load order, file:line), which definition wins, and every patch that touched it. For "No ThingDef named X", duplicate defs and "which mod wins"; mod=<ref> lists a mod's defs.`

const descPatches = `PatchOperations and their simulated outcome (same order and semantics as the game). failed=true lists operations that matched nothing, with the reason. For "Patch operation … failed" log lines.`

const descHarmony = `Harmony patches read from mod assemblies: target=<Type.Method> lists every patch on that method with its owner; mod=<ref> one mod's patches; shared=true methods several mods patch. For stack frames with "- PREFIX/POSTFIX owner:" lines; then read_source on the patch class.`

const descWhy = `How two mods relate: positions, declared dependencies / order / incompatibility both ways, sort constraints and violations, shared defs, patches of one on the other, shared problems. For "why must A load after B".`

const descProblems = `Static problems of the current plan: dependencies, incompatibilities, load order, def overrides, patch failures, Harmony conflicts, the log. Warning and above by default; code takes a prefix (dep, patch, harmony); ref=<p:…> shows one problem with its evidence and fix commands.`

const descChanges = `What changed in the mods since the current plan was last played (or since=…), one row per mod, the changes that affect launch first. For "it worked yesterday"; ref=<mod> gives one mod's history.`

const descLog = `For any game error or crash, call this first, before reading Player.log yourself. Clusters log:E<n> with candidate mods and roles; a patcher or a mentioned mod is not the cause by itself. text= a pasted log or stack; cluster=E<n> one cluster in full; since=<cursor> polls a running game; pattern=<id> explains a kind.`

const descFiles = `Text search in the files of the enabled mods as the game loads them (Defs/Patches/About by default, load order, shadowing). def=true finds a whole defName with its roles: defines, inherits, patches, references. For XML evidence; C# is read_source. Paged: follow next:.`

const descSource = `C# decompiled on demand. ref+type: one type (member=: one member); game=true: the game's code. search=<text> covers in=[refs] or the log's suspects and says what it skipped; scope="active": every enabled mod, repeat while pending. mode=callers: who calls a method, passing what; mode=diff: two DLL builds.`

const descEdit = `Change the current plan: enable, disable, move, swap (another copy), sort, undo, redo, checkout (a version), stage / unstage / restore, ignore_external. Stored at once and undoable; no game file is written until save_loadout or launch_game.`

const descSave = `Save the current plan to the game (ModsConfig.xml and RimArcho's links in Mods/) without starting it. Changes the list the game loads next: call with dry_run=true first, show the player and ask before the real call.`

const descLaunch = `Save the current plan like save_loadout, then start the game. Refused while any game runs. Starts a program and changes the game's list: call with dry_run=true first, show the player and ask.`

const descTestRun = `Run a plan in isolated data to menu/map/save/probe, stop; errors vs player log, last run; not_tested: proved nothing. 1.7 offline, hidden. Returns a job id: read it with job. Menu 1-2 min, map 6-7, ticks +N/60s; resident=true skips the start.`

const descTestSession = `1.7: keep one offline, hidden game per Game Config alive for test_run resident=true (start returns a job id). Ends when idle, on stop, with this server, or when the list or a Mod's files change. state, mods, defs, errors read it.`

const descJob = `A test_run or test_session start job: status waits up to 50 s and returns the result when done; list; cancel stops it and its game.`

const descPlans = `The environment's plans (named mod lists): list, new, use (switch; writes no game file), rename, remove, import, versions, follow / unfollow / sync a Workshop collection. remove deletes a plan with its whole history: ask the player first, naming the plan.`

const descFeedback = `Drafts a report for RimArcho's developer from a Feedback template (read-only): its text and a GitHub link. Nothing is sent; the player sends it from the Feedback page. No kind: the templates`

const descOps = `What RimArcho did to the player's files, newest first (read-only), with each row's origin (agent = Archo) and result. Answers "what changed?"`

const descHistory = `The current plan's history (read-only): log lists its versions (lists saved to or read from the game), diff compares two versions or a version with the current list, steps shows the undo steps. Go back with edit_loadout action=checkout.`

const descPin = `Lock a version of a mod: copy it into RimArcho's lock library and use the copy in the current plan (undoable), so Workshop updates stop reaching it. Do this before editing a mod's files. into_mods=true: into a game's Mods folder (game names it). update=true remakes it from the updated upstream; dry_run=true previews.`

const descUnpin = `Unlock a locked version: the current plan uses the upstream (usually Workshop) copy again; the locked copy stays. dry_run=true previews.`

const descPlayer = `The player's own data on mods, in RimArcho's database: tags, alias and note (shared by a mod's copies), copy_note (one copy's own). tag_rename/merge/delete/note/color change a tag on every mod (dry_run first; ask before merge or delete). Nothing reaches the game.`

const descRules = `User load-order rules: add (after, before, incompatible, attach, top, bottom, replaces — A, a continuation, meets dependencies on B — or ignore a wrong About.xml / community constraint, how an order.cycle is broken), list, remove. Rules guide sort and the order problems; they do not reorder by themselves.`

const descIgnore = `Ignore a problem (p:<hex>) until its mod's files change; undo=true stops ignoring it. Only after the player decided the problem is fine: ask first.`

const descVersionMute = `Ignore or restore (undo=true) mods' unsupported-game-version warnings for one game minor version, across all plans and games. Only when the player chooses to.`

const descScan = `Rescan the mod folders and reconcile them with RimArcho's records (new, updated, moved and vanished mods become change events). Use after the player changed mods outside RimArcho; full=true re-hashes everything (slow).`

const descExchange = `Exchange the current plan with list files and Workshop collections: export (several formats), import (replaces the plan; one undoable edit), collection (compare with, or import, a Workshop collection). Ask before replacing the player's plan.`

const descPacks = `Packs: a plan compiled into a folder with its own mod copies, settings, list and saves. list, check (read-only), build, launch, export, import, remove, stop, unlink. build copies gigabytes, launch starts the game, remove deletes: dry_run first, ask.`

const descIdentity = `RimArcho's identity of mods: answer open questions (is this new folder the mod that vanished? same, copy or unrelated), split or merge lineages. Answers rewrite history: quote the comparison from action=list or why and ask the player.`

const descHidden = `Mods another manager hid (About.xml renamed to About.xml.disabled): unhide renames it back; trash moves a hidden or unsubscribed Workshop folder to the recycle bin. Changes mod folders: dry_run=true first and ask.`

const descMaintenance = `Manage data or oversized game logs. Actions are data_update, import_rimcrow, import_rimstack, vacuum, gc, trim_log and delete_log. Show the dry run and ask the player first. Log changes need confirm=true and the preview token.`

const descCheckLinks = `Read fresh health and ownership evidence of RimArcho's links in Mods/ for the selected game, or every known game (JSON). Changes no files.`

const descRepairLinks = `Repair RimArcho's links in Mods/: remove eligible links or finish an interrupted operation; never deletes link targets. dry_run=true previews; the real call needs confirm=true after the player approves, and unproven removals need include paths.`

const descTranslations = `Enabled Mods lacking the game's language, with packageId and Workshop ID (missing=true: only those); else also Mods with their own or a pack's, and the packs.`

const descLibrary = `The mod library: every mod on this machine, one line per lineage with its copies, size, state and the plans using it. Filter with search, include, exclude; lineage=<ref> shows every copy. For "what do I have, where, used where" and cleanup.`

const descManageLibrary = `Mod library actions: move_to_locked (a spare Mods/ copy into the lock library), remove_from_plans, unsubscribe / subscribe / resubscribe Workshop items through Steam, steam_state (read-only), sync_update (a copy that misses Workshop updates, as get_mod's behind: line says). Moves or deletes folders: dry_run=true first and ask.`

const descManageSubscriptions = `Mods RimArcho installs and updates itself (Git repositories, download pages, Workshop items via SteamCMD): list, add url=…, check (finds updates, installs nothing), update, remove. dry_run=true first for add, update and remove, and ask. Items the Steam client keeps: manage_library.`

const descTextures = `PNG textures to DDS beside them (1.6; PNGs stay): status, optimize, clean. optimize: dry_run first, ask; refused while a game runs and on 1.7. cache, cache_clean: 1.7's texture cache.`

const descPublishMod = `Publish or update the user's own Mod on the Steam Workshop. A call previews and contacts nobody. Show the user the preview and get their approval before calling with confirm=true and its token: the token proves what is sent, not consent. Any change is refused. Needs Steam running and signed in.`

const descUninstall = `Preview what uninstalling RimArcho would delete, move or keep (read-only). No tool uninstalls: that is the player's decision alone.`

const descMemory = `Estimate working set (RAM in use: Task Manager, Activity Monitor, RSS), commit and VRAM for a plan. Commit room below loading low is severe, free RAM below workingSetHigh warning, else ok; unknown stays unknown. 1.7 textures cap at the card (texturesOnDemand); only 1.6 warns on VRAM. Reads headers, caches estimates. Limits: guide estimate_memory.`

const descListSaves = `Saves of every game and pack by colony, newest first: sv: reference, day, matched list, whether it loads. mod=<ref>: saves using a Mod; attention=true: with warnings or errors; review=true: what Mods add, how much saves show. Read-only.`

const descGetSave = `One save: load issues with fixes, Mod differences, playthrough (play=true: all colonists, events). content=true: content by Mod; mod=<ref>: can that Mod be removed, why. Read-only.`

const descManageSaves = `Save actions: fix (Mod fixes as one undoable list edit, then subscribes; launch=true runs), rename, copy, copy_to_current, backup, trash, choose, choose_colony, unchoose (what Can it run checks). dry_run previews fix; backup and trash preview unless confirm=true with the preview's token: ask first.`

const descListLooks = `Looks of the current plan (read-only): textures several mods ship at one path, which mod the game shows, the choices. list (filters), show (one look's override chain per slot), styles (style and random variant entries), style_choices (what can be added).`

const descManageLooks = `Choose which mod's textures the game shows for a look without reordering (apply, undo, rebuild), or keep a mod's version as a style or random variant (style_add, style_remove). Writes RimArcho's generated mods: dry_run=true first and ask.`

# 09 · Launch

How RimArcho hands a plan to the game. The behaviour below has no test yet; everything else in this area is guarded by tests (the rule each test guards is in its doc comment), and external facts about Steam and RimWorld sit as comments beside the code that relies on them.

## 1. Launch model

- A pack uses its own user data folder (`-savedatafolder`, 10 §3) and leaves the environment's ModsConfig.xml and saves untouched.

## 2. Launching a plan

- UI entry points: the top-bar launch control, "launch the game" on the Launch page, and `L`; one click launches and the status line gives the result or the refusal with its commands; "preview the launch" is read-only.
- An existing ModsConfig.xml that cannot be read refuses the launch until the player repairs or deletes it.
- Links are handled before ModsConfig.xml is written, so a failed link operation leaves the file unchanged.
- Extra arguments are stored as `env:<environmentID>:launch_args`, parsed as quoted command-line text or JSON argv, and appended last; the working directory is the game directory.
- A missing Steam refuses (`app.ErrSteamNotFound`) and suggests `archo env set --launch direct` for a native game; for Proton it says Steam is required. A missing executable names the folder searched.
- RimArcho never adds Core on launch; only Sort does.

## 3. Link deployment

- Healthy environment and pack links are not cleared on exit.
- A run of link steps checks the running game before each step, reusing a process listing up to 250 ms old (`App.stepProbe`).
- An Instance is deployable only if it is `steamcmd` or `extra`, live, not residue or `unloadable`, and not already visible to the game through another alias.
- Known limit: deleting a Mod's current settings file to reset it brings the old one back on the next write while that file exists.
- An existing `_Archo_` link's target absent from the plan is excluded when the plan has another Instance of the same package (`deploySet`).
- Writing to `Mods/` is refused when it contains, or is inside, the RimArcho data directory.

## 4. Running-game detection

- Linux reads `/proc/<pid>/exe` and `cmdline`, recognises native and Wine/Proton loaders and maps `Z:` and other Wine drives to host paths; unreadable arguments still block guarded operations.
- Other systems: detection is not implemented; games count as stopped.
- The GUI and TUI name the Game Config actually running; only a run of the selected config supplies its live error count.
- On exit: stop following the log, run a full analysis (06 §6), and suggest log analysis (§2).

## 5. Hidden Mods

- The Mod library offers the hidden-Mod actions with preview and confirmation; Can it run does not.

## 8. Acceptance

- J8: a ModsConfig.xml with an old `version` is rewritten with the current game version and does not block launch.
- J12: `archo save` writes ModsConfig.xml and links without starting a process or creating a launch record.
- H7 (pending): unpinning a locked copy swaps only the current plan and keeps the copy; other plans are unchanged.

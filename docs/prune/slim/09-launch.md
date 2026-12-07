# 09 · Launch

How RimArcho hands a plan to the game. The behaviour below has no test (each line says why in `docs/prune/rules/09.tsv`); everything else in this area is guarded by tests (the rule each test guards is in its doc comment), and external facts about Steam and RimWorld sit as comments beside the code that relies on them.

## 2. Launching a plan

- UI entry points: the top-bar launch control, "launch the game" on the Launch page, and `L`; one click launches and the status line gives the result or the refusal with its commands; "preview the launch" is read-only.

## 3. Link deployment

- Healthy environment and pack links are not cleared on exit.
- A run of link steps checks the running game before each step, reusing a process listing up to 250 ms old (`App.stepProbe`).
- Known limit: deleting a Mod's current settings file to reset it brings the old one back on the next write while that file exists.

## 4. Running-game detection

- Other systems: detection is not implemented; games count as stopped.
- On exit the log follower is closed, so the run gets the full analysis (06 §6).

## 5. Hidden Mods

- The Mod library offers the hidden-Mod actions with preview and confirmation; Can it run does not.

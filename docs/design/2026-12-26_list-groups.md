# Groups in a mod list (GitHub #98)

Approved mock-up: maintainer, 2026-12-26. Rules live in the tests named `TestRule07Groups*`, `TestRule08Groups*` and `TestRule1625Groups*`.

## Storage

- A list keeps its one flat order. Groups are kept beside it, never in it: `mod_groups` (schema 50) on `workspace`, `workspace_undo` and `loadout_version`, `''` for a list without groups. The stored entries, their fingerprint and ModsConfig.xml are the same with and without groups.
- `loadout.Groups`: id (unique in the list), name, parent id (one level), lock, members. A member is a **package id**, lower-case, without `_steam`. It stays the same when a Mod is disabled, enabled, switched to another copy, missing, merged or read by another game, and it means the same on another computer, so nothing has to be rewritten when identities change. The cost: a Mod that changes its own package id leaves its group.
- A member says whether Group by topic put it there (`auto`), and, when Sort put it outside, the package that forced it (`why`, `before`).
- Nothing stores where a group is. Its block is the longest run of its members in the list (the first of equal ones); a member elsewhere is outside its group. So an outside change of ModsConfig.xml, an import or an undo needs no repair.
- A group with no enabled Mod stays, after the group it followed.
- Folds are the window's (`ui.gui.plan.groups`), not the list's: folding is no undo step.
- RimArcho lists and packs carry the groups in `pack.json` as `groups` (optional; the format number stays, older versions ignore it).

## Sort

1. Run today's Sort. The constraints its order satisfies are the ones to keep.
2. A locked group's block becomes one unit with its order inside. Constraints it cannot meet are dropped, the weakest first.
3. Order the groups: from their present order, move one at a time while that lowers the number of Mods that would have to leave.
4. Take out the fewest Mods that let the groups keep that order (greedy cover over the transitive constraints), then put back every Mod that can return. A Mod the player placed by hand goes only when taking out others does not help.
5. The same inside each group for its sub-groups. A Mod that cannot stay in its sub-group stays in the group.
6. Order groups and single Mods with today's picking rule (what is ready, top and bottom, then the present place), and again inside each group.

Every constraint counts here, weak ones too: breaking a `loadAfter` that today's Sort keeps would be a regression. What never takes a Mod out is a preference: `loadTop`/`loadBottom` and "right after".
With no groups, step 1 is the answer.

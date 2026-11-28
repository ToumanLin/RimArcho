# Mod options that look like the game's window

2026-11-28. Status: built on branch `claude/modoptions-look-d572f5`, waiting for a review of the looks.
Specifications: 16 §2.9 "The game's window", "Values", "Changing values"; 19 §2 (settings window record).

## The problem

Mod library › Mod options showed a Mod's options as two lists: what the game's settings window drew
(labels and values in drawing order) and what the file stores (keys such as `enableFlicker`). A player
who knows the Mod's window in the game did not recognise it: two columns came out interleaved, tabs and
frames were gone, a slider and its label were separate lines, and the values that could change were in
the other list under names the game never shows.

## What I looked at

I opened 20 real settings windows in the VM with a probe (no clicking by screenshot) and compared the
game's picture with Archo Monitor's record. What real windows do:

- Most are one `Listing_Standard` column: checkboxes with the box at the right edge, a slider under a
  label that repeats the value ("Range: 35").
- Bigger Mods use two or three columns, a tab strip over a framed section, separator lines, and a
  scroll view for long lists.
- Some draw a label in one cell and a slider beside it, labelled only with its value ("100%").
- A few draw everything by hand (their own dialogs, custom rows): Monitor sees nothing there.
- About half of the Mods draw from fields of their settings object (`ref settings.flag`); the rest keep
  settings in a static class or draw from locals.

## Decisions

1. **Record where things are, not only what they are.** Monitor 0.14.0 records each control's rect,
   frames, separators, scroll views, tabs, font size and tooltip. RimArcho cuts the rects into rows and
   columns (an XY cut); nothing is hand-tuned per Mod.
2. **RimArcho's style, the game's arrangement.** No game textures, fonts or screenshots. The window is
   recognisable by its order, grouping, words and control shapes: a box right of the label, a track with
   its ends, a dot for a choice.
3. **One place to change a value.** When Monitor finds the field behind a control, that control changes
   the file directly. The stored-values list folds away under the window ("stored in the file (N)").
4. **Accent means "changes here", grey means "only in the game".** One muted line says so; no badge or
   icon per control, and no new icon anywhere (the fold marker is the chevron RimArcho already has).
5. **Columns stack when the pane is narrow**, in reading order, instead of squeezing.
6. **Matching a control to a field is conservative.** By address when the Mod draws with `ref`; by value
   only when exactly one field and one control hold that value. A wrong match would write the wrong
   option, so everything else stays read-only.
7. **A value at its default can be set here** only when Monitor read the key the Mod stores it under
   from `ExposeData`. Guessing the key from the field name would write a value the Mod never reads.
8. **Record again at close.** The first frame misses what the player changes in that opening; a second
   record at close (only when something was touched) keeps the page true without asking the player to
   open the window twice.
9. **Without a record**, stored keys get the Mod's own translated label when exactly one Keyed entry is
   named after the key; the key stays on hover. No guessing beyond that.

## Mock-ups

A window with tabs, a frame and two columns (accent = `[x]`, `●━━`; grey = `( )`, `○──`):

```
in the game's window (Nov 27, 2026)
 [Main features]  Extra features   Needs filter
┌──────────────────────────────────────────────────────────────┐
│ ┌ Comforts wiki ┐          Comfort need rate   105%  0 ─○── 19 │
│ ─────────────────          ─────────────────────────────────── │
│ Guests have needs    [x]   Bladder need rate   105%  0 ─○── 19 │
│ Prisoners have needs [ ]   ─────────────────────────────────── │
│ ─────────────────          Flush size          100%  0 ──○─ 6  │
│ Drink search range: 35                                         │
│ 5 ●━━━━━━━━━○──── 50                                           │
└──────────────────────────────────────────────────────────────┘
grey controls change only in the game ⓘ
› stored in the file (3)
```

A plain list where every control changes here:

```
Hauling
Haul to inventory                                   [x]
Allow corpses                                       [ ]

Maximum search distance: 24
4 ●━━━━━━○──────────────────────────────────────── 100
Stack limit for unloading              [ 75           ]
› stored in the file (4)
```

The same pane narrower than about 470 px: the two columns become one, left column first.

No record: today's list, with the Mod's own names.

```
stored in the file
Lamps flicker            ● on          (hover: enableFlicker)
Glow radius              12
colorTemperature         "warm"        (no confident name: the key)
```

## What I left out

- Per-Mod special cases, and reading windows a Mod draws entirely by hand.
- Colour swatches, images, and dropdown choices behind buttons: a button shows its label only.
- Other tabs than the open one: a record holds what one frame drew. Opening another tab in the game and
  closing the window records that tab instead.
- Writing a range (two-handle slider) or a radio choice: the stored value behind them is usually an
  enum or a struct, which RimArcho does not write.

# 16 · Interface · Details and descriptions, Can it run wording, confirmation and feedback (§4–6)

> Part of 16 · Interface. Only the rules no test guards. The rest lives in the tests named in `docs/prune/rules/16-4.tsv`.

## 4. Details and descriptions

### 4.1 Structure

- Show the preview above the Mod name at pane width, preserving aspect ratio without cropping. A missing image leaves no slot. Small thumbnails belong to the lists.

- Versions and Activity use an unnumbered search bar with a date range control at the end. Keep download actions beside the version. In Updates, link the underlined Mod name to its library entry and open history as a page without a second Back button.
- Full details share the compact toolbar icons. Keep Mod actions under the title and copy actions only on the selected copy.
- The Steam Workshop as a Mod's source is RimArcho's own two-tone drawing, a crank on a disc in the Kubai family (user, 2026-12-30): the disc with a dot said nothing of Steam. The bare crank stays the "open the Steam page" button.
- Prefer Kubai two-tone icons and their own motion. Use the line set for votes, favorites and unsubscribe. Avoid stacking generic hover effects on Kubai motion.
- Use one wrapping action row in compact details. Separate groups with space. Use accent for links, neutral for votes and edits, green for backup and verification, and red at the far end for destructive actions.
- In compact details, put the machine summary above the copy note in one block. Keep its attribution next to the summary. Use labelled icons for familiar actions and text for ambiguous actions.
- Compact details show the copy selector above the large preview, the original name under the alias and the author in the field list. Put Sync beside Latest only when eligible. Align Current on the right. Keep the two newest rows and a gap before an older known Current. Underline section headings across the pane. Use spacing, size and colour for revision states, not pills or separator dots. Reserve pills in the detail frame for tags and suggested names. Use the full detail history card above the description with at most three entries per tab and no separate update notes. Open full details for diagnostics and the complete timeline.
- Group Workshop links and reactions, keep common copy actions together and separate destructive actions. Highlight actual problems, not healthy checks or absent conflicts. Keep technical identifiers and paths available to copy without competing with the summary.
- The thumbs are 14px icons in buttons as high as the line's text buttons, in `--ctl-fg`.
- Common copy actions read as words, wrapping button by button when narrower; keys stay as key caps, destructive ones separate; the right-click menu keeps the full wording.
- The backup dialog: the places as radio rows (name, then muted: current game, version, folder), "remember this choice" and where to change it, the dry run of the picked place below a rule; the arrows move between places.
- Fields have no background or border; long values wrap in full; the copy icon follows its value; a path too long for the pane is shortened in the middle.
- The version notice does not repeat the version, source and size shown under the name.

### 4.2 Full-screen details

- A wide Mod card on the left; Copies, Used in, Fields, History on the right; Technical across the bottom; one column under 900px; cards numbered 1–6.
- Tab moves the focus through the page.

### 4.3 Description source and rendering

- Text in description images is read on this computer, only when the player asks, by a downloaded reader (`internal/imgtext`; behaviour: `TestRule164ImageText*`, `TestRule164Translate*`, `imagetext.mjs`). No AI, no account, no translation of RimArcho's own: "web translation" opens Bing Translator with the text, and that click is what sends it.
- A picture the page shows scaled down (720 px) is read from its original, downloaded for the reading and removed after it. Without the original, the copy is read and kept as provisional: the text shows, and the button is offered again the next time the details open (`TestRule164ImageTextOriginal`, `TestRule164ImageTextProvisional`). Lines are found on a copy at most 1,200 px wide, letters read from the full picture (measured 2027-01-01 on 127 originals: wider copies found no more).
- Looks: one quiet text button at the right of the description's heading is the only thing added to the page; its words change, nothing moves. The text lies transparent on the picture, faintly tinted under the pointer; copy and web translation float at the picture's top right corner while the pointer or the focus is on it (beside a picture under 240 px wide).
- Outside facts (measured 2026-12-31): Bing Translator's page translates only the first 1,000 characters, refuses an address over about 4,096 characters, keeps line breaks in the source box but joins paragraphs in the translation, and without `to` uses the language chosen last.
- The model reads Latin, Chinese and Japanese. Korean and Cyrillic come out as low-confidence nonsense (0.64 to 0.86 against 0.90 and more), so such pictures say "some text not recognised" instead.
- Open: description search does not exist yet, so the text is not searchable across Mods.
- Look: covered `[spoiler]` text is a solid block in the text colour (light scheme) or the faint grey (dark), as on Steam; open, it is plain text. The TUI draws dim ░ (#72).
- External fact: `GetPublishedFileDetails` returns only the default text; the localized API needs a Web API key, so translations come from the Workshop page, which shows the default text when there is no translation.

### 4.4 Images

- Compact details: the GUI draws description images inline; the TUI shows one muted [images ×N] line and lists [image host] placeholders; full-screen details show the images.

### 4.5 Report a suspicious Mod

- The preview lists warning files, sizes and hashes. Only a player can choose to attach them (20 MiB total). Send the report first. Attachment progress and retry belong in Background Tasks, with no second report. The private relay holds only encrypted attachments, for up to 30 days.

- Reports are private leads the maintainer reads and confirms by hand; nothing is automatic. It is a Feedback kind, never a dialog.
- The verdict comes back through the replies' check, not a mechanism of its own (behaviour: `TestRule16SuspectVerdictBack`). Looks: in My reports the row has the Workshop icon, the Mod's name and a pill (received grey, checked: not malicious green, on the known-bad list red, could not be checked amber), the maintainer's note as the developer's reply, no follow-up; a new verdict is said once on the status line, on the known-bad list as a warning.

## 5. Can it run wording

- Nearly every item has ignore and dismiss (§2.4); a new item kind names its ignore or why it has none.

## 6. Confirmation and feedback

- A GUI sort still running after 180 ms (`press.js` PENDING_MS) turns its button busy and says "sorting…"; S while it runs does nothing.

### 6.1 Sort outcome and completion API

- Steps-after-sort look: a strip of chips is the title (done green with a check, current accented, skipped dashed and struck through); one row per Mod with its position and, muted, what requires it; no row icons; buttons name the action without a count.

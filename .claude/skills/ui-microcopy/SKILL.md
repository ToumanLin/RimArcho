name: ui-microcopy
description: Write conventional, human-standard UI text (nav items, buttons, tabs, page titles, section headers, status labels, empty states, tooltips, toasts, settings, dialogs). Use this skill whenever building, editing, or reviewing ANY interface that contains text — web apps, dashboards, desktop tools, mobile screens, mockups, HTML/React artifacts, even when the user only asks for "a UI" or "a page" and never mentions copy. Also use when the user complains that UI text sounds like AI, is too wordy, too conversational, or "talks to the user". Prevents "Claude Language": descriptive, sentence-like, self-narrating UI text.
---

# UI Microcopy

UI text is a **label system**, not prose. Users scan it, they don't read it. Every string should be something a user has already seen in other software and recognizes instantly.

## The core problem: "Claude Language"

When Claude writes UI text, it tends to describe what the element *means* or *does* in a full thought, as if the interface were narrating itself. The result is logical but not how real products are written.

Symptoms:
- Nav items and titles phrased as questions or sentences ("can it run", "what's in my library")
- Labels that describe the *purpose* instead of naming the *thing* ("game log" is fine, but "see what happened this session" is not)
- Status headlines written as a character speaking ("it runs; look at 1 item before you play")
- Lowercase sentence fragments with semicolons or dashes
- Buttons that describe the outcome in a clause ("see the problem and fixes", "do not warn about this again")
- Second-person narration ("you have no mods yet, add one to get started" as a section header)
- Counting or explaining inline in a heading ("2 handle before launch")

If the UI feels like it is *talking to* the user, it is wrong. UI text *labels*; it does not speak.

## The test

Before writing any string, ask:

1. **What is this element?** (nav item, button, section, status, tooltip)
2. **What would Settings / Gmail / VS Code / Steam / Figma / GitHub call it?** Use that word.
3. **Could this string appear in a bubble from a character?** If yes, rewrite it.
4. **Is there a shorter standard word?** Use it.

If the string would not exist in a mainstream app, it is probably Claude Language.

## Rules by element type

### Navigation, tabs, page titles
- Noun or noun phrase, 1 to 2 words. Name the *area*, not the *question it answers*.
- Title Case or Sentence case, picked once and used everywhere. Never all-lowercase unless the whole design system is deliberately lowercase and the user asked for it.
- Prefer established terms: Home, Dashboard, Diagnostics, Logs, Library, Packs, Settings, Import, Export, History, Saves, Review.

### Buttons and actions
- Verb or verb + noun, 1 to 3 words: Enable Odyssey, Inspect, Details, Restore, Dismiss, Ignore, Retry, Apply, Cancel.
- Name the action, not its consequence. Put consequences in a tooltip or dialog.
- Primary button states the exact action ("Enable Odyssey", not "Yes, turn it on").
- Dismissive actions are short: "Ignore", "Don't show again", "Not now".

### Section headers and groups
- Name the category. Optionally append a count as a badge, not inside the sentence.
- Use standard severity vocabulary: Errors, Warnings, Info, Notices, Updates.

### Status summaries
- State the state, then the detail on a second line.
- Pattern: `Status word` + `Detail`. Example: **Ready** / "1 warning to review."
- Never phrase the status as speech.

### Descriptions and helper text
- One short sentence, subject first, present tense, no filler.
- Explain *what* and *why* only if the label alone is ambiguous.
- Sentence case, ends with a period only if it is a full sentence.

### Empty states, toasts, errors, dialogs
- These are the *only* places where a full sentence is normal.
- Keep to: what happened, then what to do. "No saves found. Import a save to get started."
- Errors: say what failed, then the fix. No blame, no cutesy tone, no "oops".

### Tooltips
- Fragment or one short sentence that clarifies a label. Not a paragraph.

## Rewrite examples

| Claude Language | Conventional |
|---|---|
| can it run | Diagnostics |
| game log | Logs |
| it runs; look at 1 item before you play | Ready · 1 item to review |
| cannot start | Blocking Issues (or Errors) |
| handle before launch | Warnings |
| may cause errors | Potential Issues |
| worth knowing | Notes (or Info) |
| see the problem and fixes | Details (or Inspect) |
| do not warn about this again | Ignore (or Don't show again) |
| enable Odyssey | Enable Odyssey (already fine: verb + noun) |
| checked 20 mods; the code of 2 is not read yet | 20 mods scanned · 2 pending |
| 6 mods' 1.7 warnings are ignored | 6 ignored (1.7) |
| no mod changed | No changes |
| no update waiting (checked Dec 13) | Up to date · Checked Dec 13 |
| part of Combat Extended does not take effect | Combat Extended: partially inactive |
| it changes things Odyssey adds, and Odyssey is not enabled | Requires Odyssey, which is disabled. |
| what's in my library | Library |
| let's get you set up | Setup |
| something went wrong, try again | Couldn't load data. Retry |

## Style constraints

- **Length**: nav/buttons ≤ 3 words, headers ≤ 4 words, helper text ≤ 1 sentence.
- **Casing**: choose one convention (Title Case for nav/buttons/headers, Sentence case for descriptions) and apply it consistently. Never mix per-element.
- **Punctuation**: no semicolons, em dashes, or trailing ellipses in labels. Use `·` or a separate line to join two facts.
- **Voice**: no first person ("my"), no addressing the user in labels ("you"), no personality. Neutral and functional.
- **Numbers**: show counts as badges or leading numerals ("2 Warnings"), never woven into a clause.
- **Consistency**: one concept = one word everywhere. If it is "Mods" in the sidebar, do not call it "add-ons" in a dialog.
- **Domain terms**: keep the app's own vocabulary (mod, pack, save), but wrap it in standard UI grammar.

## Process

1. Draft the structure first (what elements exist).
2. For each text slot, write the label as a noun or verb phrase using standard terms.
3. Put any needed explanation into a *secondary* line, tooltip, or dialog rather than the label itself.
4. Do a final pass over every string: read each aloud as a nav item or button. If it sounds like a sentence someone would *say*, shorten it into a label.
5. Check consistency of casing, terminology, and punctuation across the whole screen.

## When the user supplies their own copy or a style guide

Follow it exactly. This skill is the default only when no copy conventions are given. If the user asks for a playful, conversational, or lowercase brand voice, that overrides this skill.

## RimArcho overrides

This skill came from GitHub #78 (2026-12-13). Where it and the project disagree, the project wins:

- **Casing**: Sentence case for every label, nav item, button and header, in every language (decision D28 in `docs/00-top-level-design.md`). Ignore the Title Case suggestion and the Title Case examples above ("Blocking Issues" reads "Blocking issues" here).
- **Joining facts**: " · " joins two facts in a label-style line; `TestWording` allows it there and nowhere else (16 §7.3). After ": " or "; " the next fragment starts lowercase (`view.Fragment`, `fragment` in JS).
- **Names already decided**: Diagnostics (not "Can it run"), Game log, Game config; severity groups Won't start / Fix before launch / Possible errors / Notes.
- **English strings are translation keys**: renaming one renames it in every `internal/l10ndata/locale/<lang>/*.json`. CLI and MCP output keep their wording unless the change is meant for them.
- **Long explanations** move to tooltips (`view.Action.Tip`), not deleted: the agent still reads them.
- **First person singular** in project text (I/me), never we/us.

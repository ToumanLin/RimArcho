# 16 · Interface · Layers and shared view models (§1)

> Part of [16 · Interface](README.md). Slim draft: only the rules no test guards; the rest are in docs/prune/rules and the tests they name.

## 1. Layers and shared view models

- Surfaces edit through typed app interfaces (SetTags/SetAlias/SetNote…), never by building CLI arguments; cmds.Execute only for read-only text (dry-runs, show, typed archo commands).
- Rule 1: business rules belong only in app or view; a surface-level condition like 'if Workshop Mod then…' is a defect.
- Rule 3: interface translations are feature JSON under internal/l10ndata/locale/<lang>/, go:embed; a new locale dir adds a language; view selects; GUI gets base + supplemental tables.
- Rule 4: every disk-writing action has a preview, can be undone or says why not, and reports in the status line; only actions beyond undo confirm first (02 §1; 16 §6).

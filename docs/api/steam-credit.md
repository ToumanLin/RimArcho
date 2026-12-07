# Steam credit: GUI API contract

Subscribe after downloading (11 §1): the Go side is `internal/surface/gui/credit.go` and `subscribe.go` (Wails methods, no HTTP), the frontend `assets/js/credit.js`. The contract (request shapes, prompt rules, task progress, handoff and retention) is held by the tests named in [docs/prune/rules.tsv](../prune/rules.tsv) (rows `API§…`); the full earlier text is in git history (`git log -- docs/api/steam-credit.md`).

## Query and answer

- Preserve unsubmitted answers on API failure. Close this dialog only after API success; dismissed batches never return. (Open: the frontend currently closes the dialog before `CreditAnswer` runs.)

## Limits and validation

- Steam and direct game launches do not honor the handoff lock, leaving a small race between process checks and external launches. The real client may download again; downloads and recycling may temporarily need double space. Steam uses the currently signed-in client account.

# ARCH · Maintenance boundaries

Start with the smallest change that preserves existing behavior outside the request. A local defect rarely justifies replacing the surrounding structure.

- Locate the owner and lifetime before proposing new state. Prefer an existing scoped owner when it meets the contract.
- For a shipped mod, check saved identities, old saves and public consumers only where touched. A renamed persisted key may require a compatible reader. Verify by loading an old fixture and checking the next save if authorized.
- Distinguish required dependencies, optional integrations, load order and actual code references. Avoid adding a framework to a standalone mod without a demonstrated need.

Explain the consequence and recovery path of a material design choice. Preserve the maintainer's decision when tradeoffs depend on priorities.

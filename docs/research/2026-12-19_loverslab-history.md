# Can LoversLab supply version history?

**Recommendation: keep history unknown, not empty.** RimArcho can read a page stamp
and offer file choices. Neither establishes which older releases exist or which
archive belongs to a release. Keep the browser and manual archive path; do not
advertise rollback or treat every selector row as a version.

## Public evidence

[Invision's IP.Downloads version control description](https://invisioncommunity.com/news/invision-community/9648-40-ipdownloads-version-control/)
distinguishes prior changelogs from permission to download prior files.
Its [integration announcement](https://invisioncommunity.com/news/invision-community/new-rest-api-endpoints-webhooks-and-zapier-updates-r1322/)
also describes a new-version event. An event about future uploads does not
enumerate past releases. These are platform capabilities, not a LoversLab
contract. This review found no public LoversLab documentation confirming a
history endpoint, retention policy, guest visibility or stable revision IDs.
No sign-in, live file requests or real archives were used.

## Source review at ba9a11a4

- [Page metadata](../../internal/subscribe/page.go): parsePageInfo reads a
  single PageInfo, including JSON-LD softwareVersion and date metadata.
  Stamp describes the page, not the contents of a selected archive.
- [LoversLab client](../../internal/subscribe/loverslab.go): LoversLabPage
  accepts a clean file page, not a query link. Files resets the action map
  and may follow a single generic choice to a selector. The walker accepts
  download links and forms, not a revision list. Identical link targets
  collapse; different targets may share a name. Follow takes a temporary,
  page-bound ID. Never use that ID as a durable version key.
- [Install and update](../../internal/app/subscribepage.go): page installs
  record the page stamp or a player-download fallback. An older archive
  supplied while the page says 2.0 can therefore be recorded as 2.0.
  Supporting pins would require separating the observed page stamp from
  the selected revision and verifying the archive association.

## What would justify changing this?

First obtain public documentation or sanitized structural evidence for two
revisions of one item, including a notes-only entry and multiple files for
one release. Establish whether entries are inline or loaded separately,
how pagination ends, and whether revision identity survives label changes.
Expose notes only where explicit. Require a revision-specific file association
before offering an older download. Preserve the existing session, agreement,
host and cooldown checks; never synthesize action URLs or persist form tokens.
A challenge, missing markup or partial list must not imply zero releases.

[Offline parser test](../../internal/subscribe/loverslab_history_test.go):
a synthetic 2.0 page has a changelog link named 1.0.zip and two same-name
variants. Only the variants become choices. The query names are invented;
this checks the current parser boundary, not live site compatibility.

Run on Windows: `node scripts/gotest.mjs -run TestLoversLab ./internal/subscribe`.

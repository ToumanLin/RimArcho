-- The daily usage count's storage (README "Usage count"; 16 §2.14 "Usage count"). Create it
-- once, and again after a change (every statement is IF NOT EXISTS):
--   npx wrangler d1 execute rimarcho-usage --remote --file=schema.sql
-- No IP and no sender hash is stored anywhere here.

-- one row per install (its random ID, made on the player's computer) and UTC day, kept
-- RETENTION_DAYS (180) days; POST /forget deletes an ID's rows at once, POST /mine shows them.
-- first: the ID had no earlier day within the retention period (a new install, or one back
-- after it). WITHOUT ROWID makes the primary key the table, so a count writes one row.
CREATE TABLE IF NOT EXISTS ping (
  id TEXT NOT NULL,
  day TEXT NOT NULL,
  app TEXT NOT NULL,
  build TEXT NOT NULL,
  surface TEXT NOT NULL,
  os TEXT NOT NULL,
  lang TEXT NOT NULL,
  lang_auto INTEGER NOT NULL,
  sys_lang TEXT NOT NULL,
  games TEXT NOT NULL,
  format INTEGER NOT NULL,
  first INTEGER NOT NULL DEFAULT 0,
  beta_enabled INTEGER,
  beta_ok INTEGER,
  beta_failed INTEGER,
  PRIMARY KEY (id, day)
) WITHOUT ROWID;

-- totals without IDs: days older than the retention period (the daily cron rolls them up),
-- and counts over a sender's daily cap (capped), which are never stored under their ID
CREATE TABLE IF NOT EXISTS ping_day (
  day TEXT NOT NULL,
  app TEXT NOT NULL,
  build TEXT NOT NULL,
  surface TEXT NOT NULL,
  os TEXT NOT NULL,
  lang TEXT NOT NULL,
  lang_auto INTEGER NOT NULL,
  sys_lang TEXT NOT NULL,
  games TEXT NOT NULL,
  format INTEGER NOT NULL,
  pings INTEGER NOT NULL DEFAULT 0,
  first INTEGER NOT NULL DEFAULT 0,
  capped INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (day, app, build, surface, os, lang, lang_auto, sys_lang, games, format)
) WITHOUT ROWID;

-- shared Mod facts (16 §2.14 "Shared Mod facts"): one row per install ID and fact, with the
-- last day it was sent; kept RETENTION_DAYS, deleted by POST /forget. The corpus exports
-- per-fact counts (COUNT(DISTINCT id)), never the IDs (README "Shared Mod facts").
CREATE TABLE IF NOT EXISTS fact_upload (
  id TEXT NOT NULL,
  day TEXT NOT NULL,
  kind TEXT NOT NULL,
  a TEXT NOT NULL,
  b TEXT NOT NULL,
  c TEXT NOT NULL,
  PRIMARY KEY (id, kind, a, b, c)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS fact_upload_day ON fact_upload (day);

-- suspicious Mod reports (16 §4.5 "Report a suspicious Mod"; README "Suspicious Mod reports"):
-- what the player saw before sending, one row per report: the Workshop ID, RimArcho's version,
-- the scan's level, its rules and levels (JSON [{rule, level}]), the SHA-256 of each DLL (JSON
-- array), note, flagged files (JSON), Workshop update seconds and truncation flag. No IP, sender
-- hash or install ID. Private leads kept RETENTION_DAYS; attachment state expires separately
-- at upload_expires (Unix seconds). Existing tables need suspect-upload-migration.sql once.
CREATE TABLE IF NOT EXISTS suspect_report (
  n INTEGER PRIMARY KEY,
  day TEXT NOT NULL,
  workshop TEXT NOT NULL,
  app TEXT NOT NULL,
  level TEXT NOT NULL,
  rules TEXT NOT NULL,
  dlls TEXT NOT NULL,
  note TEXT NOT NULL DEFAULT '',
  files TEXT NOT NULL DEFAULT '[]',
  updated INTEGER NOT NULL DEFAULT 0,
  truncated INTEGER NOT NULL DEFAULT 0,
  upload_state TEXT NOT NULL DEFAULT '',
  upload_expires INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS suspect_report_workshop ON suspect_report (workshop);
CREATE INDEX IF NOT EXISTS suspect_report_day ON suspect_report (day);

-- the maintainer's verdict on a reported Workshop item (README "Suspicious Mod reports",
-- scripts/suspect-verdict.mjs): clean (checked, not malicious), listed (checked, malicious, on
-- the signed known-bad list) or unchecked (could not be checked), an optional short note and
-- when it was set (ISO time). Every report of the item reads it with its own token (GET
-- /suspect/status/<n>); an item without a row is "received". Deleted by the daily cron once
-- no report of the item remains and it is older than RETENTION_DAYS.
CREATE TABLE IF NOT EXISTS suspect_verdict (
  workshop TEXT PRIMARY KEY,
  verdict TEXT NOT NULL CHECK (verdict IN ('clean', 'listed', 'unchecked')),
  note TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);

-- Existing USAGE databases only, once before the new Worker. Fresh installs use schema.sql.
ALTER TABLE suspect_report ADD COLUMN files TEXT NOT NULL DEFAULT '[]';
ALTER TABLE suspect_report ADD COLUMN updated INTEGER NOT NULL DEFAULT 0;
ALTER TABLE suspect_report ADD COLUMN truncated INTEGER NOT NULL DEFAULT 0;
ALTER TABLE suspect_report ADD COLUMN upload_state TEXT NOT NULL DEFAULT '';
ALTER TABLE suspect_report ADD COLUMN upload_expires INTEGER NOT NULL DEFAULT 0;

-- Dedicated diagnostics database only; do not apply to usage or feedback.
CREATE TABLE IF NOT EXISTS transport_research_day (
  day TEXT NOT NULL,
  kind TEXT NOT NULL,
  bucket TEXT NOT NULL,
  n INTEGER NOT NULL CHECK (n > 0),
  PRIMARY KEY (day, kind, bucket)
) STRICT, WITHOUT ROWID;

-- Optional longitudinal records. No address, exact timestamp, request headers or free text.
CREATE TABLE IF NOT EXISTS transport_research_install (
  day TEXT NOT NULL, install_id TEXT NOT NULL, target TEXT NOT NULL, sample TEXT NOT NULL,
  delivery TEXT NOT NULL, country TEXT NOT NULL, region TEXT NOT NULL, asn INTEGER NOT NULL,
  pattern TEXT NOT NULL, beijing TEXT NOT NULL, lang_group TEXT NOT NULL,
  extra TEXT NOT NULL, config TEXT NOT NULL,
  PRIMARY KEY(day, install_id, target, sample)
) STRICT, WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS transport_research_by_install ON transport_research_install(install_id,day);

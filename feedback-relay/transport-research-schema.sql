-- Dedicated diagnostics database only; do not apply to usage or feedback.
CREATE TABLE IF NOT EXISTS transport_research_day (
  day TEXT NOT NULL,
  kind TEXT NOT NULL,
  bucket TEXT NOT NULL,
  n INTEGER NOT NULL CHECK (n > 0),
  PRIMARY KEY (day, kind, bucket)
) STRICT, WITHOUT ROWID;

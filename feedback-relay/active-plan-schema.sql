-- Only the public envelope. No key material or install data.
CREATE TABLE IF NOT EXISTS active_study_plan (
 slot INTEGER PRIMARY KEY CHECK(slot=1),
 revision INTEGER NOT NULL CHECK(revision BETWEEN 1 AND 99999999),
 envelope TEXT NOT NULL CHECK(length(envelope) BETWEEN 1 AND 2048)
) STRICT;

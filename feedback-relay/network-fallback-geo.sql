-- No IP, install ID or per-request record. One counter per UTC day and network.
CREATE TABLE IF NOT EXISTS network_fallback_geo (
 day TEXT NOT NULL, country TEXT NOT NULL, region TEXT NOT NULL, asn INTEGER NOT NULL,
 n INTEGER NOT NULL CHECK(n>0), PRIMARY KEY(day,country,region,asn)
) WITHOUT ROWID;

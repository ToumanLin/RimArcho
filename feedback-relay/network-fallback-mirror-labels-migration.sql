-- Run once on an existing database whose route CHECK lacks mirror-4 and mirror-5 (README "Worker contract"),
-- before deploying a Worker that accepts them. Run as one D1 file import; counts are kept.
CREATE TABLE network_fallback_day_mirrors (
  day TEXT NOT NULL,
  target TEXT NOT NULL,
  method TEXT NOT NULL,
  attempt INTEGER NOT NULL,
  dimension TEXT NOT NULL,
  route TEXT NOT NULL CHECK (route IN ('', 'direct', 'proxy', 'local-proxy', 'mirror-1', 'mirror-2', 'mirror-3', 'mirror-4', 'mirror-5')),
  stage TEXT NOT NULL CHECK (stage IN ('', 'dns', 'connect', 'proxy', 'tls', 'headers', 'http', 'network')),
  result TEXT NOT NULL CHECK (result IN ('', 'ok', 'redirect', '4xx', '5xx', 'other-http', 'timeout', 'canceled', 'error')),
  latency TEXT NOT NULL CHECK (latency IN ('', 'lt250ms', 'lt1s', 'lt3s', 'lt10s', 'gte10s')),
  lang_group TEXT NOT NULL DEFAULT 'unclassified' CHECK (lang_group IN ('zh-Hans', 'other', 'unclassified')),
  n INTEGER NOT NULL CHECK (n > 0),
  PRIMARY KEY (day, target, method, attempt, dimension, route, stage, result, latency, lang_group),
  CHECK (
    (dimension = 'accepted' AND lang_group = 'unclassified' AND attempt = 0 AND target = 'all' AND method = 'all'
      AND route = '' AND stage = '' AND result = '' AND latency = '')
    OR (
      target IN ('api', 'download', 'raw', 'web') AND method IN ('get', 'head', 'options') AND (
        (dimension = 'outcome' AND attempt = 0 AND route = '' AND stage = '' AND result <> '' AND latency = '')
        OR (attempt BETWEEN 1 AND 5 AND route <> '' AND (
          (dimension = 'route_stage_result' AND stage <> '' AND result <> '' AND latency = '')
          OR (dimension = 'route_latency' AND stage = '' AND result = '' AND latency <> '')
        ))
      )
    )
  )
) STRICT, WITHOUT ROWID;

INSERT INTO network_fallback_day_mirrors (day, target, method, attempt, dimension, route, stage, result, latency, lang_group, n)
SELECT day, target, method, attempt, dimension, route, stage, result, latency, lang_group, n FROM network_fallback_day;
DROP TABLE network_fallback_day;
ALTER TABLE network_fallback_day_mirrors RENAME TO network_fallback_day;

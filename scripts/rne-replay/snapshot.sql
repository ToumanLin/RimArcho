-- Aggregate-only snapshot. Choose a fixed start and end for reproductions.
SELECT day, kind, bucket, n
FROM transport_research_day
WHERE day BETWEEN date('now','-20 days') AND date('now')
  AND (kind IN (
      'normal:paired','fallback:paired',
      'normal:zh-Hans:paired','fallback:zh-Hans:paired',
      'normal:other:paired','fallback:other:paired',
      'normal:quic-family-paired','fallback:quic-family-paired')
    OR kind GLOB 'op:workshop:*'
    OR kind GLOB 'op:workshop-read:*'
    OR kind GLOB 'op:notes-policy:*'
    OR kind GLOB 'op:steam:page:network:build:*:role:*'
    OR kind GLOB 'op:github:*:network:result-total')
ORDER BY day, kind, bucket;

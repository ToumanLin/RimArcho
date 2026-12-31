# Network Beta 4: connection reuse and download tails (2026-12-31)

The Host and Beijing harness used the public, verified Beta 3 descriptor and
HTTPS backup assets. It never launched the downloaded programs or sent reports.
The Windows and Linux harnesses used the same Go transport. This measures the
backup origin, not Steam CDN, GitHub or a player's complete update.

## Method

- Small: alternate a new transport and an already open pool for the same
  206,023-byte final part of the Windows ZIP. Compare status, byte length and
  identical content; inspect httptrace.GotConn.Reused, not just elapsed time.
  This isolates handshake cost; it does not time a full RSC bootstrap.
- ZIP: alternate serial and two-worker reads of all six parts on the warm
  pool. Measure through SHA-256 verification and close, including the new
  final disk read. All 24 copies matched the digest of the signed 84,092,103-byte
  archive. Rounds 1-3 measured the parallel prototype; rounds 4-6 added
  the idle watchdog and single retry. No retry was needed in the live runs.
- Reset: on both machines, reconfiguring the test process forced a fresh
  connection on the next check, then reuse on the following one. No OS
  interface was changed. Synthetic tests cover an address change during an
  active read, unchanged and unreadable interfaces, and stale completions.
- The highest observed time in six pairs is not a p95 or p99 estimate.
  Beijing full downloads split 3-3. Do not infer a general throughput gain.

| Site | Object | Pairs | Before median ms | After median ms | Before max ms | After max ms | Faster pairs |
|---|---|---:|---:|---:|---:|---:|---:|
| host | small | 12 | 74.0 | 37.0 | 145 | 48 | 12 |
| host | zip | 6 | 2300.5 | 1613.0 | 4432 | 1749 | 6 |
| bj | small | 12 | 1296.0 | 354.5 | 1330 | 690 | 12 |
| bj | zip | 6 | 6905.5 | 6882.5 | 10868 | 7641 | 3 |

Paired milliseconds in collection order, before/after:

- host small: 145/48, 75/34, 84/22, 85/38, 52/22, 78/20, 73/44, 61/45, 58/21, 115/36, 65/41, 71/41
- host zip: 4432/1719, 2338/1427, 2263/1313, 1896/1607, 2524/1749, 2005/1619
- bj small: 1014/690, 1299/342, 890/371, 1105/360, 1305/389, 1302/361, 1309/653, 1330/347, 1293/347, 1211/349, 1317/342, 1117/328
- bj zip: 10868/6859, 7219/6769, 6890/6920, 6921/7641, 6806/6667, 6733/6906

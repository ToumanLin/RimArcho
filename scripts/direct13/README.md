# Direct HTTP experiment for 1.3 (lab only)

Not a client feature. The direct13 build tag exposes the existing study transports
only in the lab. Do not run this on player machines. No proxy, mirror, cookies,
redirect following, uploads or secrets. Observations go to stdout; no body logging.
Only use a freshly prepared local DNS reference. Use your own test nodes.

From the repository root, with an existing scratch folder and Python 3:

    python scripts/direct13/reference.py > dns.json
    go build -tags direct13 -o probe ./scripts/direct13
    ./probe <dns.json >host.jsonl
    ./probe hands <dns.json >host-hands.jsonl
    node scripts/gotest.mjs -tags direct13 ./scripts/direct13 ./internal/feedback ./internal/netcfg

Use a Linux amd64 build and the same fresh DNS snapshot for the second node
(bj.jsonl and bj-hands.jsonl). Run the two modes sequentially. Validate and
summarize the four files with python scripts/direct13/report.py <scratch-folder>.
The reference file contains public metadata, not an assertion that either node
can fetch it locally. Do not commit snapshots or reuse stale ECH configurations.

- System IPv4 addresses must match GitHub's published service ranges, the
  existing Raw guard, or the site's reference A records. Otherwise use only
  approved reference addresses, clearly separated from system-resolved results.
  Disagreement is not proof of tampering. No request to the unexpected address.
- Every leg gets a fresh connection. Three rotations of the method order,
  three seconds between requests per site, twelve seconds between rounds.
  Different sites run concurrently. This is a quick paired screen, not the
  long residual-blocking isolation protocol. Stop the site for the rest of
  the round on 403, 429 or a recognized challenge.
- GitHub Web and LoversLab: up to 32 KiB of public HTML with site markers,
  not full downloads. API: parse the repository identity. Raw: check the same
  pinned 16 KiB and digest as the GitHub study. Worker: parse /health.
  8443 only on our control. ECH requires the site's own HTTPS record. An
  unsupported method is not an error. QUIC v1 uses HTTP/3, not 0-RTT.
- The hands follow-up negotiates ALPN against the same reference addresses
  at both sites without sending any HTTP request. It cannot establish that
  a web page is usable. No challenge is solved or replayed.
- TotalMS excludes DNS and includes reading the bounded response. ReadyMS
  includes connection establishment. The byte count is bytes read by the
  application, not traffic on the wire. Compare same-site legs only.

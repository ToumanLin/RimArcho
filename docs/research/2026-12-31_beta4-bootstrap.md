# Network Beta 4: bootstrap and update stages, 2026-12-31 UTC

## Beijing ingress

Two Host health attempts (TLS ceiling 1.2 and 1.3) established TCP in
290/300 ms and reset before the handshake completed. On the VPS a
short capture restricted to the test source and TCP 443 showed inbound
client data, a server ACK and an inbound RST in each sequence. No server
RST was seen. The service was active; its own HTTPS health check returned
200. This locates the symptom, not the resetting device. Host failure
is not evidence that the Beijing service is down for mainland users.
No service, DNS, certificate or firewall change. No packet capture saved.

## Steam bootstrap

Three sequential downloads per site per policy of the unlisted Beta RSC
package using anonymous steamboot.Fetch in disposable directories. Fresh
destination each run, connections may be reused. No launch, subscription,
installation or upload. All 12 passed the published SHA-256 check:
466061aa6b4811f0b68dfa9353ca15f681fcfdd7b3ee597d1b6e1ca1449a1604.

| Site / policy | Total ms | Chunk phase ms | Login incl. directory ms | Failed mainland-provider requests |
|---|---|---|---|---|
| Host original | 2189/2037/2033 | 749/753/712 | 469/399/385 | 0/0/0 |
| Host revised | 2195/2684/2050 | 782/617/715 | 516/783/451 | 0/0/0 |
| Beijing original | 10897/15256/7181 | 6058/4098/4588 | 1890/9662/1169 | 86/86/86 |
| Beijing revised | 8744/6616/6678 | 4451/3383/3541 | 1874/1338/1356 | 3/3/3 |

All runs had 55 successful other Steam CDN requests (including manifest).
A separate Beijing diagnostic run saw two TLS certificate verification
errors and one HTTP 403 on the known mainland-provider group, then
completed and verified in 9530 ms. This does not prove why individual
players took over a minute. Do not weaken TLS or infer country-wide blocking.
Keep a failed host at the back of the same package's original candidate
set until it works again. No persistent blacklist. The request reduction
is clearer evidence than speed given non-interleaved runs and login noise.

## Rollout

Deploy the compatible operation validator before shipping any client with
steps. Existing v1 records without steps still count, never as zero-duration
samples. No D1 migration. A single admitted delivery may add one independent
histogram per attempted stage, split by channel, role and system language.
Do not add these bins to count deliveries. In parallel CDN reads the band
is the slowest request per provider group; mixed means successes and failures.
The labels are not individual nodes or player locations. Update discovery
can precede the existing end-to-end download timer. Streaming SHA work is
part of transfer; the verify stage is final comparison. No change to consent
or upload budget.

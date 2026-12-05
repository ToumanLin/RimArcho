# Can it run speed on the corpus bench (#34, 2026-12-05)

I took the W49 weekly corpus run (real players' lists, replayed against the research Mod library) as a benchmark, made Can it run faster where the benchmark showed time, and checked that the findings stay the same. Branch `claude/canrun-speed-3e0f2c`, base `8415205d`.

## Summary

- **Result**: p99 analysis time of all bench logs is 0.47 of base on 1.7 and 0.39 on 1.6. Per group: 1.7 slow-analysis 0.49, slow-facts 0.32, slow-save 0.64, median 0.70; 1.6 slow-analysis 0.39, slow-facts 0.37, slow-save 0.38, median 0.63 (p99 = the slowest log of the group; median of two runs each).
- **Correctness**: findings, clusters, Harmony owners and sort order are the same for every log, except two kinds of difference, both explained below: four 1.7 logs and three 1.6 logs lose a `patch.too-slow` note because the operation now finishes inside the step budget, and one 1.7 log (L1) has a Harmony finding that differs between the two base runs as well.
- **Stop condition** ("top groups' p99 ≤ 50 % of base"): met for slow-analysis and slow-facts on both versions, for 1.6 slow-save, and for all logs together on both; not met for 1.7 slow-save (0.64) and the median groups (0.70, 0.63), where the save, the API check and the Def phase, each about a second, are what is left and none of them halves by the changes here.
- **Round 2** (section 8): head `641377fb` against round 1's `def28285`, 1.7 median group 0.70 (p50) and 0.71 (p99), all logs 0.69; 1.6 median 0.89. The 0.5 target of the median groups is not met: the save's remaining churn needs a Def fact set per load folder. The #52 operation went from 9.9 s to milliseconds, and the L1 Harmony difference was a Workshop update between runs.

The bench is the research setup, not a player's machine: one host (Ryzen 9 7950X, NVMe, Windows 11 with real-time antivirus), a library of 5,464 Mods (1.6) and its 1.7 counterpart, each log's list replayed after the previous one in the same home. Ids, Mod names and results stay in the private corpus repository; this report names logs only as L1, L2 … (the mapping to log ids is in the private corpus repository, `bench/34/report-labels.txt`).

## 1. The bench

Sets (`RimArcho-corpus/bench/34/`, `scripts/bench34.py select`, seed 34), from `weekly/run/2026-W49/results-<mm>.jsonl`:

| Group | Choice | 1.6 | 1.7 |
| --- | --- | ---: | ---: |
| slow-analysis | 25 slowest by `analysis_ms` | 25 | 25 |
| slow-facts | 15 slowest by patch facts | 15 | 15 |
| slow-save | 15 slowest by save | 15 | 15 |
| median | 15 at random around the median (fixed seed) | 15 | 15 |
| all | the union | 49 | 56 |

Runner (`scripts/bench34.ps1`, frozen once it ran): a copy of the weekly research home after W49 (`D:\RimArcho-test\bench34\seed-<v>`, never the weekly home itself) per run, the Mod's user data root pointed at the copy, `spikes/corpusrun` built at the revision with `git archive`, one warm-up log (a fixed log before the bench in that week's order) and then the ids in chunks of 40, the copy deleted after the run. Base and candidate ran alternately, two runs each, with nothing else heavy on the machine; per id the median of the runs is taken, then p50/p90/p99/max per group (`bench34.py compare`). With 15–25 logs a group, p99 is its slowest log.

Correctness: `findings`, `clusters`, `harmony` (owners sorted: the spike prints them in map order) and `sort` of every log are compared between every base run and every candidate run.

## 2. Results

### 1.7 (base `8415205d` ×2, candidate `def28285` ×2)

#### 1.7 slow-analysis (25 logs)

| ms | base p50 | p90 | p99 | max | cand p50 | p90 | p99 | max | p99 cand/base |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| analysis | 15656 | 19560 | 20408 | 20408 | 4824 | 8165 | 10082 | 10082 | 0.49 |
| defs | 1250 | 1900 | 2100 | 2100 | 946 | 1150 | 1600 | 1600 | 0.76 |
| patches | 11350 | 12950 | 13650 | 13650 | 790 | 2650 | 3950 | 3950 | 0.29 |
| parse | 114 | 482 | 526 | 526 | 116 | 474 | 512 | 512 | 0.97 |
| sim | 324 | 4311 | 5123 | 5123 | 260 | 1613 | 3034 | 3034 | 0.59 |
| facts | 10898 | 11795 | 11957 | 11957 | 419 | 646 | 686 | 686 | 0.06 |
| api | 538 | 1150 | 1900 | 1900 | 510 | 997 | 1600 | 1600 | 0.84 |
| harmony | 44 | 235 | 562 | 562 | 46 | 218 | 522 | 522 | 0.93 |
| refs | 274 | 687 | 873 | 873 | 272 | 687 | 889 | 889 | 1.02 |
| save | 2900 | 4100 | 4400 | 4400 | 1600 | 2450 | 2650 | 2650 | 0.60 |
| read | 124 | 129 | 133 | 133 | 124 | 128 | 132 | 132 | 0.99 |
| cpu | 29468 | 36789 | 39780 | 39780 | 13695 | 22554 | 27234 | 27234 | 0.68 |

#### 1.7 slow-facts (15 logs)

| ms | base p50 | p90 | p99 | max | cand p50 | p90 | p99 | max | p99 cand/base |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| analysis | 14217 | 19560 | 20408 | 20408 | 2416 | 6160 | 6480 | 6480 | 0.32 |
| defs | 977 | 1900 | 2100 | 2100 | 702 | 1150 | 1600 | 1600 | 0.76 |
| patches | 11650 | 12950 | 13000 | 13000 | 779 | 1700 | 1750 | 1750 | 0.13 |
| parse | 112 | 322 | 332 | 332 | 110 | 332 | 332 | 332 | 1.00 |
| sim | 302 | 813 | 823 | 823 | 242 | 826 | 844 | 844 | 1.02 |
| facts | 11216 | 11912 | 11957 | 11957 | 419 | 538 | 592 | 592 | 0.05 |
| api | 94 | 824 | 886 | 886 | 90 | 761 | 810 | 810 | 0.91 |
| harmony | 42 | 106 | 116 | 116 | 43 | 100 | 122 | 122 | 1.05 |
| refs | 245 | 484 | 490 | 490 | 242 | 482 | 484 | 484 | 0.99 |
| save | 606 | 4000 | 4350 | 4350 | 391 | 2450 | 2500 | 2500 | 0.57 |
| read | 124 | 126 | 133 | 133 | 122 | 128 | 132 | 132 | 0.99 |
| cpu | 20437 | 37609 | 39780 | 39780 | 8226 | 18546 | 19601 | 19601 | 0.49 |

#### 1.7 slow-save (15 logs)

| ms | base p50 | p90 | p99 | max | cand p50 | p90 | p99 | max | p99 cand/base |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| analysis | 7838 | 12689 | 13208 | 13208 | 5018 | 8368 | 8476 | 8476 | 0.64 |
| defs | 1600 | 2000 | 2300 | 2300 | 999 | 1200 | 1350 | 1350 | 0.59 |
| patches | 714 | 4700 | 5600 | 5600 | 690 | 2600 | 2800 | 2800 | 0.50 |
| parse | 116 | 524 | 550 | 550 | 114 | 528 | 547 | 547 | 0.99 |
| sim | 278 | 2818 | 3786 | 3786 | 329 | 1576 | 1760 | 1760 | 0.47 |
| facts | 228 | 1485 | 1500 | 1500 | 214 | 492 | 496 | 496 | 0.33 |
| api | 616 | 1200 | 1250 | 1250 | 581 | 986 | 1000 | 1000 | 0.80 |
| harmony | 98 | 174 | 182 | 182 | 92 | 168 | 186 | 186 | 1.02 |
| refs | 238 | 636 | 670 | 670 | 236 | 628 | 658 | 658 | 0.98 |
| save | 3600 | 5200 | 5250 | 5250 | 2050 | 2850 | 3050 | 3050 | 0.58 |
| read | 125 | 129 | 129 | 129 | 124 | 128 | 130 | 130 | 1.00 |
| cpu | 20374 | 33930 | 35844 | 35844 | 14531 | 23648 | 24390 | 24390 | 0.68 |

#### 1.7 median (15 logs)

| ms | base p50 | p90 | p99 | max | cand p50 | p90 | p99 | max | p99 cand/base |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| analysis | 6616 | 8161 | 8762 | 8762 | 4284 | 5542 | 6140 | 6140 | 0.70 |
| defs | 1750 | 2100 | 2200 | 2200 | 901 | 1300 | 1400 | 1400 | 0.64 |
| patches | 265 | 1400 | 1900 | 1900 | 218 | 804 | 1050 | 1050 | 0.55 |
| parse | 42 | 144 | 200 | 200 | 42 | 150 | 185 | 185 | 0.93 |
| sim | 130 | 1274 | 1686 | 1686 | 110 | 448 | 574 | 574 | 0.34 |
| facts | 58 | 211 | 450 | 450 | 36 | 206 | 290 | 290 | 0.65 |
| api | 503 | 973 | 1100 | 1100 | 478 | 854 | 874 | 874 | 0.80 |
| harmony | 55 | 141 | 142 | 142 | 52 | 130 | 137 | 137 | 0.96 |
| refs | 172 | 465 | 466 | 466 | 168 | 463 | 466 | 466 | 1.00 |
| save | 3600 | 4150 | 4250 | 4250 | 1900 | 2400 | 2650 | 2650 | 0.62 |
| read | 122 | 126 | 127 | 127 | 124 | 126 | 126 | 126 | 0.99 |
| cpu | 17117 | 22984 | 23632 | 23632 | 12062 | 17031 | 19554 | 19554 | 0.83 |

#### 1.7 all (56 logs)

| ms | base p50 | p90 | p99 | max | cand p50 | p90 | p99 | max | p99 cand/base |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| analysis | 8237 | 18555 | 20070 | 20408 | 4411 | 7144 | 9428 | 10082 | 0.47 |
| defs | 1450 | 2000 | 2200 | 2300 | 970 | 1300 | 1400 | 1600 | 0.64 |
| patches | 1900 | 12000 | 13000 | 13650 | 759 | 2600 | 2800 | 3950 | 0.22 |
| parse | 110 | 469 | 526 | 550 | 110 | 460 | 528 | 547 | 1.01 |
| sim | 302 | 2650 | 4625 | 5123 | 250 | 1462 | 2079 | 3034 | 0.45 |
| facts | 383 | 11269 | 11912 | 11957 | 283 | 525 | 675 | 686 | 0.06 |
| api | 538 | 1150 | 1800 | 1900 | 510 | 985 | 1550 | 1600 | 0.86 |
| harmony | 50 | 172 | 428 | 562 | 49 | 165 | 406 | 522 | 0.95 |
| refs | 245 | 644 | 712 | 873 | 242 | 632 | 709 | 889 | 1.00 |
| save | 3400 | 4250 | 5200 | 5250 | 1800 | 2500 | 2850 | 3050 | 0.55 |
| read | 124 | 128 | 130 | 133 | 124 | 128 | 130 | 132 | 1.00 |
| cpu | 20765 | 34187 | 37609 | 39780 | 12765 | 21476 | 24390 | 27234 | 0.65 |

### 1.6 (base `8415205d` ×2, candidate `def28285` ×2)

#### 1.6 slow-analysis (25 logs)

| ms | base p50 | p90 | p99 | max | cand p50 | p90 | p99 | max | p99 cand/base |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| analysis | 7398 | 15412 | 16784 | 16784 | 4714 | 5774 | 6596 | 6596 | 0.39 |
| defs | 1800 | 2300 | 2450 | 2450 | 1250 | 1550 | 1600 | 1600 | 0.65 |
| patches | 818 | 8150 | 11050 | 11050 | 558 | 1100 | 1800 | 1800 | 0.16 |
| parse | 95 | 222 | 350 | 350 | 92 | 228 | 362 | 362 | 1.03 |
| sim | 159 | 1416 | 2686 | 2686 | 168 | 487 | 907 | 907 | 0.34 |
| facts | 202 | 7566 | 10882 | 10882 | 185 | 366 | 532 | 532 | 0.05 |
| api | 426 | 766 | 887 | 887 | 396 | 671 | 806 | 806 | 0.91 |
| harmony | 60 | 148 | 273 | 273 | 58 | 138 | 256 | 256 | 0.94 |
| refs | 258 | 438 | 490 | 490 | 252 | 432 | 490 | 490 | 1.00 |
| save | 3750 | 4350 | 4500 | 4500 | 2100 | 2500 | 3000 | 3000 | 0.67 |
| read | 132 | 135 | 144 | 144 | 131 | 135 | 139 | 139 | 0.96 |
| cpu | 19562 | 27874 | 33280 | 33280 | 13992 | 17382 | 20046 | 20046 | 0.60 |

#### 1.6 slow-facts (15 logs)

| ms | base p50 | p90 | p99 | max | cand p50 | p90 | p99 | max | p99 cand/base |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| analysis | 8693 | 16626 | 16784 | 16784 | 5009 | 5774 | 6284 | 6284 | 0.37 |
| defs | 1900 | 2100 | 2300 | 2300 | 1300 | 1550 | 1600 | 1600 | 0.70 |
| patches | 1600 | 10300 | 11050 | 11050 | 612 | 1100 | 1800 | 1800 | 0.16 |
| parse | 98 | 260 | 350 | 350 | 95 | 260 | 362 | 362 | 1.03 |
| sim | 169 | 577 | 1148 | 1148 | 184 | 487 | 907 | 907 | 0.79 |
| facts | 1218 | 8802 | 10882 | 10882 | 284 | 392 | 532 | 532 | 0.05 |
| api | 450 | 692 | 766 | 766 | 406 | 609 | 694 | 694 | 0.91 |
| harmony | 62 | 148 | 154 | 154 | 59 | 138 | 148 | 148 | 0.96 |
| refs | 258 | 381 | 490 | 490 | 252 | 376 | 484 | 484 | 0.99 |
| save | 3800 | 4450 | 4500 | 4500 | 2250 | 2500 | 3000 | 3000 | 0.67 |
| read | 132 | 135 | 136 | 136 | 132 | 135 | 138 | 138 | 1.02 |
| cpu | 21898 | 29250 | 33280 | 33280 | 14195 | 17094 | 19476 | 19476 | 0.59 |

#### 1.6 slow-save (15 logs)

| ms | base p50 | p90 | p99 | max | cand p50 | p90 | p99 | max | p99 cand/base |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| analysis | 7056 | 8096 | 14458 | 14458 | 4690 | 5288 | 5473 | 5473 | 0.38 |
| defs | 1900 | 2450 | 2450 | 2450 | 1200 | 1550 | 1550 | 1550 | 0.63 |
| patches | 336 | 1800 | 7550 | 7550 | 308 | 660 | 780 | 780 | 0.10 |
| parse | 36 | 178 | 178 | 178 | 38 | 176 | 199 | 199 | 1.11 |
| sim | 79 | 1416 | 1466 | 1466 | 88 | 396 | 465 | 465 | 0.32 |
| facts | 108 | 310 | 7463 | 7463 | 96 | 206 | 308 | 308 | 0.04 |
| api | 380 | 664 | 865 | 865 | 357 | 560 | 671 | 671 | 0.78 |
| harmony | 46 | 117 | 121 | 121 | 46 | 112 | 116 | 116 | 0.96 |
| refs | 133 | 360 | 438 | 438 | 132 | 354 | 432 | 432 | 0.99 |
| save | 3950 | 4350 | 4400 | 4400 | 2200 | 2500 | 3000 | 3000 | 0.68 |
| read | 132 | 134 | 144 | 144 | 130 | 135 | 138 | 138 | 0.96 |
| cpu | 19187 | 23976 | 24492 | 24492 | 13414 | 16742 | 16843 | 16843 | 0.69 |

#### 1.6 median (15 logs)

| ms | base p50 | p90 | p99 | max | cand p50 | p90 | p99 | max | p99 cand/base |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| analysis | 6019 | 7626 | 7819 | 7819 | 3809 | 4692 | 4924 | 4924 | 0.63 |
| defs | 1800 | 2300 | 2350 | 2350 | 1100 | 1500 | 1500 | 1500 | 0.64 |
| patches | 108 | 218 | 302 | 302 | 118 | 231 | 298 | 298 | 0.99 |
| parse | 14 | 29 | 34 | 34 | 14 | 30 | 34 | 34 | 1.00 |
| sim | 36 | 94 | 180 | 180 | 40 | 110 | 165 | 165 | 0.92 |
| facts | 28 | 94 | 146 | 146 | 30 | 104 | 150 | 150 | 1.03 |
| api | 322 | 477 | 490 | 490 | 302 | 430 | 443 | 443 | 0.90 |
| harmony | 28 | 70 | 72 | 72 | 28 | 67 | 70 | 70 | 0.96 |
| refs | 124 | 206 | 209 | 209 | 124 | 198 | 202 | 202 | 0.96 |
| save | 3500 | 4300 | 4450 | 4450 | 2000 | 2250 | 2500 | 2500 | 0.56 |
| read | 131 | 134 | 134 | 134 | 131 | 133 | 139 | 139 | 1.04 |
| cpu | 14328 | 20336 | 20530 | 20530 | 10601 | 13336 | 13640 | 13640 | 0.66 |

#### 1.6 all (49 logs)

| ms | base p50 | p90 | p99 | max | cand p50 | p90 | p99 | max | p99 cand/base |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| analysis | 7034 | 9178 | 16784 | 16784 | 4459 | 5473 | 6596 | 6596 | 0.39 |
| defs | 1900 | 2300 | 2450 | 2450 | 1200 | 1500 | 1600 | 1600 | 0.65 |
| patches | 300 | 3050 | 11050 | 11050 | 298 | 780 | 1800 | 1800 | 0.16 |
| parse | 32 | 170 | 350 | 350 | 32 | 168 | 362 | 362 | 1.03 |
| sim | 79 | 551 | 2686 | 2686 | 88 | 449 | 907 | 907 | 0.34 |
| facts | 116 | 1262 | 10882 | 10882 | 106 | 325 | 532 | 532 | 0.05 |
| api | 386 | 606 | 887 | 887 | 362 | 536 | 806 | 806 | 0.91 |
| harmony | 46 | 117 | 273 | 273 | 46 | 112 | 256 | 256 | 0.94 |
| refs | 176 | 364 | 490 | 490 | 178 | 358 | 490 | 490 | 1.00 |
| save | 3800 | 4350 | 4500 | 4500 | 2100 | 2350 | 3000 | 3000 | 0.67 |
| read | 132 | 134 | 144 | 144 | 131 | 134 | 139 | 139 | 0.96 |
| cpu | 19031 | 24140 | 33280 | 33280 | 13210 | 16742 | 20046 | 20046 | 0.60 |

### Slowest logs after

1.7, the five slowest logs after (median of two runs, ms; base in parentheses):

| log | analysis | defs | sim | facts | api | harmony | refs | save |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| L2 | 10082 (13257) | 1300 (1450) | 3034 (4625) | 507 (704) | 1600 (1900) | 406 (428) | 889 (873) | 1750 (2650) |
| L3 | 9428 (14674) | 1150 (1250) | 2079 (5123) | 278 (383) | 1550 (1800) | 522 (562) | 709 (711) | 2650 (4400) |
| L4 | 8476 (13208) | 1000 (1100) | 1760 (2650) | 492 (1500) | 1000 (1250) | 185 (182) | 657 (669) | 2650 (5150) |
| L5 | 8368 (12689) | 970 (1100) | 1575 (2240) | 496 (1485) | 986 (1100) | 161 (167) | 627 (634) | 2850 (5250) |
| L6 | 8165 (18703) | 1100 (1200) | 1613 (1841) | 675 (8983) | 997 (1100) | 141 (149) | 687 (687) | 2300 (4100) |

1.6, the five slowest logs after (median of two runs, ms; base in parentheses):

| log | analysis | defs | sim | facts | api | harmony | refs | save |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| L7 | 6595 (9059) | 1200 (1750) | 597 (551) | 325 (427) | 806 (887) | 256 (273) | 490 (484) | 2500 (4350) |
| L8 | 6284 (16784) | 830 (981) | 907 (1148) | 531 (8802) | 609 (691) | 138 (144) | 484 (489) | 2300 (4000) |
| L9 | 5773 (8487) | 1400 (2050) | 354 (316) | 206 (201) | 535 (605) | 130 (148) | 376 (381) | 2500 (4500) |
| L10 | 5602 (15412) | 993 (1800) | 480 (436) | 366 (7566) | 694 (765) | 148 (154) | 358 (363) | 2250 (4050) |
| L11 | 5489 (8918) | 1300 (842) | 449 (2686) | 215 (220) | 515 (563) | 100 (106) | 400 (395) | 2200 (3800) |

## 3. Correctness

Final revision against base, every pair of runs: 1.7 has 18 differing pairs in 5 logs, 1.6 has 12 in 3 logs; all are the two cases below. Every other log is identical in findings, clusters, Harmony owners and sort order, in every pair.

- **`patch.too-slow` gone on 7 logs (1.7: L12, L13, L14, L15; 1.6: L16, L11, L17)**. In base, one operation of the same framework Mod (`.../BodyDef[...]//li[... ancestor::li[contains(def, 'Head')] ...]`) went past the step budget in the general XPath engine and was not simulated (`patch.too-slow`, info). With `ancestor::` in the fast evaluator (4fe91dbc) it finishes inside the budget and is simulated. No other finding of those logs changes. The fast evaluator gives the engine's nodes for every expression it takes (`TestFastMatchesEngine`, `TestFastRandomExpressions` over 151 seeds with `ancestor::` atoms).
- **L1 (1.7)**: a `harmony.shared-target` finding with one subject more or fewer. It also differs between the two base runs, so it is not caused by these changes. The Harmony owners of that list come from Mods whose facts are collected in parallel; I have not found the source of the nondeterminism (follow-up).
- Earlier candidate runs showed two measurement artefacts that are not product differences: the spike prints `harmony.owners` in map order (compared sorted), and its `typeOwners` takes the first row in row order for a tie (one 1.6 log, L18, at one revision; gone at the final one).

## 4. Why save took so long, and logs without a check

**Logs without a `check` record** in the weekly results: the analysis was already fresh because the log has the same list as the log before it (23 of 23 in 1.6, 125 of 126 in 1.7; the one other has the same resolved set). Nothing is missing.

**Save share.** The research home's store is not a pile of old runs: it holds one analysis and 9,412 fact sets. A fresh home with the same sources (`seed-16fresh`, `corpusrun setup`) saved about 20 % faster, and its first log paid 248 s of a cold security cache; the accumulated store is not the cause. The save cost on the bench was about 2.5 s fixed for a 5,464-Mod library plus about 2.8 ms per Mod whose Def facts were read again. The re-reads came from conditional load folders: 1,229 of the 5,464 Mods have `LoadFolders.xml` with `IfModActive`, and consecutive random lists flip those conditions. Each flip meant a new content key, so the Mod's Def facts were read, a new set was written, and the old one was deleted, about 560 disabled Mods per log. A list saved again after the same list took about 0.5 s.

For a player this is real but smaller: a player's consecutive checks share most of their list, so fewer conditions flip than between two strangers' lists. The fixes below do not depend on that: a flip of a patch-only folder no longer changes the key, and a flip back finds the previous set.

## 5. Changes

In order of measured gain. Each commit updates the spec section that owns the behaviour (05, and 02 for the new cache file), has a CHANGELOG line under Unreleased and tests on synthetic data.

| Commit | Change | Where it showed |
| --- | --- | --- |
| c462e3be | Failed-patch reasons: each Mod's other-version XML listed once per run (`sim.otherDefs`), stale-name compares only the target Mods' names (`knowledge.ownedBy`), a node's creator by binary search (`sim.creator`) instead of `nodes × operations` | `otherVersion` 179 s → 7 s CPU on the 1.7 profile; slow-facts group |
| 2cef616c | Save: keep a Mod's previous Def set when only its load folders changed (`store.previousFolders`); checkpoint the WAL every 65,536 pages during the save instead of 1,000 | save −40 %; WAL checkpoint 44 s → 13 s CPU |
| 882bcc3a | A fact set already stored counts as one row when save chunks are batched (`store.storedSets`) | fewer save transactions |
| d9b31953 | Cached disabled-Mod facts without content fields, the kept-set check only when needed; `folder-inactive` lists each conditional folder once (`sim.folderDefs`) | `inactiveFolder` 28 s → 2 s CPU |
| 7ab2a713 | A save chunk prepares its statements once and looks a set up before inserting it (`stageTx`) | save |
| bdc77b37, 86cf706c | The Def fact set's key leaves out folders only a condition loads that hold no Defs, Assemblies or Lunar/Components (`Resolved.DefKey`, `ContentState.FactKey`); the version view keeps the full key | fewer re-reads on condition flips; 86cf706c fixes the 8 cluster differences bdc77b37 caused (a disabled Mod's DLL view follows the full key) |
| 262c4204 | `translate()` with literal arguments builds its replacer once per expression | 1.9–2.3 s of one 1.7 list's simulation |
| 24387eb4 | The Mods' load folders resolved on the workers | defs −12 % |
| 4fe91dbc | The fast XPath evaluator takes `ancestor::` where only existence or a comparison reads it (`ancestorsOK`) | 0.4 s each for six framework operations; L12 9.9 s → 7.0 s |
| 019fadd8 | An element's text compared with a string without building it (`Doc.TextIs`) | `//li[.="…"]` operations |
| f7de5917, def28285 | A `//name` step passes over Defs whose subtree holds no element of that name (`Index.MayHold`, a 256-bit name set per Def kept with the Def index) | `//ResearchProjectDef[…]` and the like, 0.1–0.2 s each |
| 02055864 | The missing game API cache is one file (`cache/apicheck/pack.txt`) read once and written once per check, instead of two small files per DLL | API phase; see below |

**API cache on the bench.** Every bench run starts from a copy of the weekly home, whose API cache is still in the per-DLL files of the old format. The pack holds only what the warm-up log used, so each later log moves the files it needs into the pack (one file read each), which is what a player's first check after updating does. The bench therefore shows the first check after the update (API −15 %), not later ones; on the slowest log, file opens were still most of the API phase's CPU after the change, all of them in that migration.

Left as they were: the 20 ms pause every 30 ms of save (`yieldAnalysisWrite`), which lets other writers in by design.

## 6. Profiles

CPU profile of the whole 1.7 bench run (`-cpuprofile`, all 56 logs and the warm-up), cumulative seconds of the functions that mattered, base `8415205d` against the final revision `def28285`. Worker goroutines are their own roots in a profile, so the analysis row leaves out the API and Harmony workers, listed apart. After the change the WAL checkpoint happens once, in `TruncateWAL` after the save, instead of every 1,000 pages inside it:

| Function (cumulative CPU s) | base | after |
| --- | ---: | ---: |
| analysis, its own goroutine (AnalyzeContext) | 420.3 | 143.8 |
| analyze.Run | 288.1 | 63.5 |
| simulate | 44.1 | 26.5 |
| patchFindings | 211.7 | 13.9 |
|   reasons | 209.0 | 11.4 |
|   otherVersion | 179.0 | 6.9 |
|   inactiveFolder | 27.7 | 2.1 |
| resolveContent | 10.9 | 2.3 |
| activeDefs | 11.6 | 11.3 |
| API workers: hashes and names (CheckAPI.func1) | 15.3 | 12.7 |
| API workers: check (CheckAPI.func2) | 65.9 | 49.3 |
| Harmony workers (harmonyLayer.func1) | 18.4 | 16.9 |
| save (SaveAnalysisContext) | 115.9 | 51.6 |
|   stageContent | 63.4 | - |
|   stageContentKnown | - | 26.7 |
|   cleanAnalysisWrites | 43.3 | 17.3 |
|   WAL checkpoint | 43.8 | 12.8 |
| TruncateWAL | 0.5 | 12.8 |
| CachedDefs | 29.6 | 27.1 |
| RefIndex | 9.5 | 9.5 |
| engine XPath (SelectLimit) | 10.4 | 1.9 |
| fast XPath (SelectFast) | 30.5 | 21.2 |

1.6:

| Function (cumulative CPU s) | base | after |
| --- | ---: | ---: |
| analysis, its own goroutine (AnalyzeContext) | 333.8 | 108.2 |
| analyze.Run | 129.8 | 26.4 |
| simulate | 17.5 | 7.6 |
| patchFindings | 83.7 | 6.7 |
|   reasons | 81.2 | 5.1 |
|   otherVersion | 66.9 | 2.4 |
|   inactiveFolder | 10.8 | 0.8 |
| resolveContent | 12.8 | 1.1 |
| activeDefs | 10.4 | 7.1 |
| API workers: hashes and names (CheckAPI.func1) | 15.3 | 9.8 |
| API workers: check (CheckAPI.func2) | 59.6 | 32.6 |
| Harmony workers (harmonyLayer.func1) | 33.5 | 12.8 |
| save (SaveAnalysisContext) | 186.2 | 56.3 |
|   stageContent | 101.7 | - |
|   stageContentKnown | - | 30.2 |
|   cleanAnalysisWrites | 71.4 | 19.2 |
|   WAL checkpoint | 83.5 | 13.3 |
| TruncateWAL | 0.9 | 13.3 |
| CachedDefs | 37.5 | 25.7 |
| RefIndex | 6.9 | 5.5 |
| engine XPath (SelectLimit) | 7.0 | 0.2 |
| fast XPath (SelectFast) | 8.3 | 5.5 |

## 7. What is left

- The slowest 1.7 list (L2, 2,069 Mods, 22,499 operations) spends most of its simulation on `//li[…]` searches of the whole document, which the per-Def name sets cannot narrow (nearly every Def has an `li`). An index of elements by name in document order would, but it has to follow every insertion in the middle of the document.
- The Harmony fact cache has the same one-file-per-DLL shape as the API cache had (4,147 files on the bench): 0.4 s on the slowest list.
- The nondeterministic Harmony finding of L1 (follow-up).

## 8. Round 2 (2026-12-05)

Branch `claude/heuristic-rosalind-02a0ad`, forked from master `90444c25` (round 1's end point is `def28285` in product code). Same bench, sets and seeds as round 1; two runs per revision, alternated, nothing else heavy on the machine.

### Method changes

- **Warm API cache.** Round 1's runs started from the weekly home's API cache in the old per-DLL format, so every log moved files into the pack (section 5). Round 2 runs a revision once over every id to build a warm `cache/apicheck/pack.txt` per version and copies it into each run's home before the warm-up log (`scripts/bench34r2.ps1 -Overlay`, private corpus repository). Revisions before the pack format ignore it.
- **Workshop updates.** The research home's Steam client keeps updating the Workshop items the 1.7 home reads. Each run now records the newest Workshop folder time before and after (`<out>.ws.txt`). Two of the ten main runs saw an update during the run (base `8415205d` run 1, head run 2); base run 1 was also about 60 % slower than base run 2 on every group, so the base comparison below uses run 2 and round 1's base runs.
- **Def steps and slowest operations.** `spikes/corpusrun` records `defs` (the Def phase's steps) and `slow_ops` (each check's slowest patch operations) per log.

### Results

1.7, round 1's end point `def28285` ×2 against head `641377fb` ×2 (ms; p50 and p99 per group, p99 is the group's slowest log):

| group | analysis p50 | p99 | defs p50 | api p50 | harmony p50 | refs p50 | save p50 | save p99 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| slow-analysis (25) | 6111 → 4970 | 17218 → 11933 | 1300 → 1056 | 656 → 558 | 126 → 72 | 402 → 0 | 2300 → 1850 | 4700 → 5100 |
| slow-facts (15) | 4688 → 2505 | 12388 → 7490 | 996 → 624 | 146 → 114 | 64 → 50 | 290 → 0 | 986 → 404 | 3800 → 3050 |
| slow-save (15) | 8096 → 5238 | 17107 → 8878 | 1400 → 1036 | 890 → 684 | 249 → 129 | 328 → 0 | 3250 → 2200 | 7000 → 3250 |
| median (15) | 6497 → 4548 | 10064 → 7174 | 1396 → 996 | 720 → 590 | 290 → 123 | 196 → 0 | 2950 → 2550 | 4600 → 3350 |
| all (56) | 6876 → 4738 | 17218 → 11933 | 1350 → 996 | 760 → 578 | 186 → 84 | 350 → 0 | 2850 → 2050 | 7000 → 5100 |

1.6, `def28285` ×2 against head ×2:

| group | analysis p50 | p99 | defs p50 | api p50 | harmony p50 | refs p50 | save p50 | save p99 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| slow-analysis (25) | 4882 → 4084 | 9408 → 5604 | 1300 → 1000 | 368 → 358 | 202 → 54 | 249 → 0 | 2150 → 2000 | 2950 → 2750 |
| slow-facts (15) | 5304 → 4408 | 6648 → 5604 | 1300 → 1100 | 378 → 362 | 156 → 54 | 249 → 0 | 2250 → 2200 | 2950 → 2750 |
| slow-save (15) | 4789 → 3952 | 5601 → 4944 | 1300 → 1000 | 361 → 307 | 146 → 40 | 128 → 0 | 2200 → 2050 | 2950 → 2750 |
| median (15) | 3800 → 3365 | 5065 → 4438 | 1050 → 926 | 284 → 286 | 84 → 25 | 116 → 0 | 1950 → 1900 | 2500 → 2350 |
| all (49) | 4547 → 3942 | 9408 → 5604 | 1250 → 970 | 348 → 332 | 126 → 40 | 168 → 0 | 2150 → 2000 | 2950 → 2750 |

1.7 slow-save against base `8415205d`: analysis p99 17107 → 8878 against base run 2 alone (0.52; p50 8694 → 5238, 0.60), 13208 → 8878 against round 1's two base runs (0.67), and 20660 → 8878 against both of today's base runs (0.43, inflated by run 1). The save phase alone: p99 9100 → 3250 (today's base) and 5250 → 3250 (round 1's base).

1.7, the five slowest logs after (median of two runs, ms; `def28285` in parentheses): L3 11933 (17218), L2 11413 (14032), L6 9039 (12120), L4 8878 (17107), L12 8384 (13247).

### Targets

- **Median groups ≤ 0.5× of `def28285`**: not met. 1.7 analysis p50 0.70, p99 0.71; 1.6 p50 0.89, p99 0.88. The floor is below.
- **1.7 slow-save ≤ 0.5× of base `8415205d`**: met only against today's disturbed base runs (0.43); 0.52 against the undisturbed one and 0.67 against round 1's. Its save phase is at 0.36–0.62 of base.
- **Harmony finding deterministic**: yes (item 5 below). Head's two 1.7 runs are identical on every log in findings, clusters, Harmony owners and sort order.

**Floor of the median groups.** On the 1.7 median group, head's 4.5 s (p50) is the save 2.55 s, the Def phase 1.0 s and the API check 0.6 s; the simulation and patch facts are below 0.3 s together. Of the save, about 40 % is the 20 ms pause every 30 ms (`yieldAnalysisWrite`, by design so other writers get in), and most of the rest is the churn of disabled Mods whose conditional load folders flip between two strangers' lists: over 57 logs `saveDefs` took about 40 s and `cleanFactSet` about 38 s of CPU, about 1.35 s a log. Reaching 0.5× (3.25 s) would need that churn gone. A trace of the misses over 15 logs found 1,812 re-read Def sets in 732 Mods, with up to 11 different keys per Mod; only 133 repeated an (Instance, key) pair seen earlier, so keeping more than one previous set per Mod would save under 8 %. What would remove it is a Def fact set per load folder instead of per Mod, a new table layout and migration, which I did not attempt in this round. A player's consecutive checks share most of their list, so they flip far fewer conditions than this bench, and on 1.6 (fewer conditional Mods in the library) the save already moved less. The Def phase is now reading the enabled Mods' cached facts and building the document; the API check is now hashing nothing twice and reading one pack.

### Correctness

Head against `def28285`, on the same Workshop state (`def28285` run 2 and head run 1): 1.7 has 13 differing fields in 11 logs, 1.6 has 7 in 6 logs. All come from master's translation packs, phase 1 (`1ae810c6`, #46), which reached this branch with the fork point and sorts a translation pack after its Mod: `sort` gains `translation` edges (1–113 per log) and one more moved Mod; L2 and L9 gain a `translation.orphan` info finding (a pack whose Mod is not in the list); L5 loses one `order.violated` warning between a Mod and its translation pack, which the new edge orders. Head against the fork point `90444c25`, run back to back on one Workshop state: no difference on any log, in 1.7 (56) or 1.6 (49).

Between the two `def28285` runs, 6 1.7 logs (L2, L3, L5 among them) differ in findings or Harmony owners, and a Workshop update fell between those runs; between the two head runs nothing differs.

### Changes

| Commit | Change | Measured effect |
| --- | --- | --- |
| fec0df33 | Save: an Instance whose version view is unchanged is not staged; the save reads the current views with their sets' keys first | 1.7 profile, 57 logs: `stageContentKnown` without `saveDefs` 30.6 → 20.7 s CPU, `publishAnalysis` 12.1 → under 10 s CPU; save p50 of the 1.7 median group 2950 → 2550 ms with the commits below |
| 6ad5ee88 | Missing game API: each DLL's sum comes from the Harmony layer, which already reads and hashes it | 1.7 API p50 720 → 590 ms (median group), 760 → 578 ms (all) |
| cc17079e | The reference index is built beside the save (it reads Mod files and no fact the save writes) | `refs` 196–402 ms p50 → 0 on every group, both versions |
| f0f4d6f9 | `(A | B | C)[pred]` with a predicate that does not count positions is evaluated as a `self::node()` step in the fast evaluator (#52) | the #52 list: see below |
| 40827c07 | The disabled Mods' cached Def facts are looked up in batches of 256 (`Store.CachedDefsMany`) | Def phase p50 1396 → 996 ms (1.7 median group), 1050 → 926 ms (1.6) |
| 641377fb | A `//name` step whose predicates need the node's string value to be one of some literals skips Defs whose 1,024-bit value-hash set holds none of them (`Index.MayHoldText`) | L2: the `//li[.="…"]` operations of 120–220 ms each drop below 68 ms except the first (159 ms, which builds the sets); L2's whole simulation 4580 → 4549 ms, within noise |
| 68a14ebe, 4705e54c | Bench harness: `defs` steps and `slow_ops` per check | — |

The Harmony phase is also lower on every group (1.7 median 290 → 123 ms p50); no commit touches it, and I attribute it to the API check no longer reading the same DLLs at the same time (6ad5ee88).

### Item 5: the Harmony finding that changed between base runs (L1)

Not a product bug. The research home's Steam client updates Workshop items while the bench runs, and the 1.7 home reads them in place: a `harmony.shared-target` finding gains or loses a subject when one of its Mods is updated between two runs. In the main bench every Harmony and findings difference between two runs of the same revision lines up with a Workshop update between them, and the runs with no update between them have none. The bench now records the Workshop state per run (above).

### #52: Milira Race FULL CE Patch

A player's 1.1.8 report on RimWorld 1.7.5028: 12,181 patch operations, 15.3 s of Mod file check, one operation 9,931 ms, `Common/BasePatches/Patches/Ordered/010_CoreBase.xml:12850` of Milira Race FULL CE Patch. The Mod is not in the research library; I downloaded it with anonymous SteamCMD into a scratch folder, checked its packageId, timed it with a harness (`spikes/op52`) on a list of 12 Mods it patches, and deleted the download afterwards. Its slow part is a Sequence of 1,337 operations holding 97 expressions of the shape `(/Defs/ThingDef[defName="…"]/comps/li | /Defs/ThingDef[@Name="…"]/comps/li | …)[compClass="…"]`. The `self::` shapes of round 1 were already fast; these went to the general engine, which walks the whole document for each: 0.08–0.8 s each. After f0f4d6f9 the fast evaluator takes them.

| List | without f0f4d6f9 | with it |
| --- | ---: | ---: |
| 12 Mods the patch needs | 1.9–3.6 s for the Sequence | 25–38 ms |
| the same plus 700 research-library Mods (13,106 operations) | 22.5 s | under 60 ms |

### Item 4: one file for the Harmony cache

Not done. The Harmony phase on head is 25–129 ms p50 per group and at most 910 ms on the slowest log, the cache is about 35 MB in 4,147 files, and a pack would be read whole and written whole by every check that adds a DLL. The API pack paid off because each DLL had two small files that the antivirus scanned; the Harmony phase does not show that cost any more.

### What is left

- The save churn of conditional load folders (per-folder Def fact sets; a schema change).
- The Def phase's remaining second on the median lists.
- The slowest 1.7 lists' simulation (L2, L3: 1.7–3.4 s) and patch facts.

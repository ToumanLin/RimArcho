"""Check both samples, report successful request medians and retain all outcomes."""
import collections
import json
from pathlib import Path
import statistics
import sys

NAMES = ["github.com","api.github.com","raw.githubusercontent.com",
         "www.loverslab.com","feedback.zixianz.com"]
LEGS = "plain split record1 seg nosni ip2 quic quic-noise tcp-ech quic-ech tcp-8443".split()
OK = {"ok","prefix-ok"}


def read(file):
    rows = [json.loads(line) for line in file.read_text(encoding="utf-8-sig").splitlines()]
    grouped = collections.defaultdict(list)
    for r in rows:
        assert r["Site"] in NAMES and r["Leg"] in LEGS
        assert r["Round"] in range(1,4)
        if r["Result"] in OK:
            assert r["Status"] in (200,206) and r["Bytes"] > 0
            assert not r["Challenge"]
            assert r["ECH"] == r["Leg"].endswith("-ech")
            assert r["HTTP"].startswith("HTTP/3") == r["Leg"].startswith("quic")
            if r["Site"] == NAMES[2]:
                assert r["Bytes"] == 16384
        grouped[r["Site"],r["Round"]].append(r)
    for site in NAMES:
        for i in (1,2,3):
            run=grouped[site,i]
            assert run and len(set(x["Leg"] for x in run)) == len(run)
            assert len(run)==len(LEGS) or run[-1]["Status"] in (403,429) or run[-1]["Result"]=="challenge"
    return rows


def show(group):
    if not group:
        return "— stopped"
    tried = [x for x in group if x["Stage"]!="skip"]
    ok = [x for x in tried if x["Result"] in OK]
    errors = collections.Counter((str(x["Status"]) if x["Status"] else x["Stage"])+":"+x["Result"] for x in tried if x not in ok)
    if not tried:
        return "— "+", ".join(sorted(set(x["Result"] for x in group)))
    timing = " / "+str(statistics.median(x["TotalMS"] for x in ok))+" ms" if ok else ""
    return f"{len(ok)}/{len(tried)}"+timing+" "+" ".join(f"{k}×{v}" for k,v in errors.items())


def report(folder):
    samples = {k:read(folder/(k+".jsonl")) for k in ["host","bj"]}
    print("# Direct 1.3 — cold connections, three rounds")
    print("\nVerified responses / attempted; median ms of successes only, excluding DNS. HTML is a prefix check. Skips are not failures.\n")
    for name, rows in samples.items():
        print(f"- {name}: {len(rows)} slots, {sum(r['Stage']!='skip' for r in rows)} requests, {sum(r['Bytes'] for r in rows)} body bytes read")
    for site in NAMES:
        print("\n## "+site)
        for name,rows in samples.items():
            dns=[x for x in rows if x["Site"]==site and x["Order"]==1]
            print(f"- {name}: "+", ".join(f"{r['DNS']}/{r['Route']} {r['DNSms']} ms" for r in dns))
        print("\n| Leg | Host | Beijing |\n|---|---|---|")
        for leg in LEGS:
            cells = [show([x for x in rows if x["Site"]==site and x["Leg"]==leg]) for rows in samples.values()]
            print("| "+" | ".join([leg,*cells])+" |")


    print("\n## LoversLab: handshake only, identical first and second reference peers")
    print("\nNegotiated ALPN / three attempts; no HTTP requests.")
    print("\n| Leg | Host | Beijing |\n|---|---|---|")
    hands = {}
    for node in samples:
        rows = [json.loads(line) for line in (folder/(node+"-hands.jsonl")).read_text(encoding="utf-8-sig").splitlines()]
        assert len(rows) == 24 and all(x["Stage"]=="handshake-only" and not x["Bytes"] for x in rows)
        hands[node] = rows
    for leg in ["plain","split","record1","seg","nosni","ip2","quic","quic-noise"]:
        cells = []
        for rows in hands.values():
            run = [x for x in rows if x["Leg"]==leg]
            assert sorted(x["Round"] for x in run)==[1,2,3]
            good = [x for x in run if x["Result"]=="negotiated"]
            text = f"{len(good)}/3"
            if good:
                text += f" {good[0]['HTTP']} / {statistics.median(x['TotalMS'] for x in good)} ms"
            cells.append(text)
        print("| "+" | ".join([leg,*cells])+" |")


if __name__ == "__main__":
    report(Path(sys.argv[1]))

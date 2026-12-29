"""The weekly increment of suggested tags: Workshop Mods missing from internal/autotag/ember.txt.gz.

    python scripts/autotags/weekly.py plan  --work W   # W/in/tNNN.json (50 Mods each), W/PROMPT.md
    (one subagent per few files: "Read W/PROMPT.md and follow it", output W/out/tNNN.json)
    python scripts/autotags/weekly.py check --work W   # missing Mods, unknown ids
    python scripts/autotags/weekly.py merge --work W   # writes the table

Keyless Steam requests only. A Mod whose page does not say what it does gets a line without
ids, so later weeks do not ask again (ParseTable skips such lines)."""
import argparse, glob, gzip, json, os, re, sys, urllib.parse, urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
sys.path.insert(0, os.path.join(ROOT, "scripts", "modtext"))
import modtext

TABLE = os.path.join(ROOT, "internal", "autotag", "ember.txt.gz")
DETAILS = "https://api.steampowered.com/ISteamRemoteStorage/GetPublishedFileDetails/v1/"
SIZE = 50


def load(p):
    with open(p, encoding="utf8") as f:
        return json.load(f)


def save(p, v):
    with open(p, "w", encoding="utf8", newline="\n") as f:
        json.dump(v, f, ensure_ascii=False, indent=0)


def table():
    with gzip.open(TABLE, "rt", encoding="utf8") as f:
        return dict(l.split(":", 1) for l in f.read().splitlines() if ":" in l)


def vocabulary():
    """Broad ids with their names, and the sub-tags as (id, parent)."""
    d = os.path.join(ROOT, "internal", "autotag")
    with open(os.path.join(d, "autotag.go"), encoding="utf8") as f:
        names = dict(re.findall(r'"([a-z-]+)": "([^"]+)"', f.read().split("var Names")[1].split("\n}")[0]))
    with open(os.path.join(d, "subtags.go"), encoding="utf8") as f:
        subs = [(i, p) for i, _, p in re.findall(r'\{"([a-z0-9-]+)", "([^"]+)", "([a-z0-9-]+)"\}', f.read())]
    return names, subs


def plan(a):
    os.makedirs(os.path.join(a.work, "in"), exist_ok=True)
    os.makedirs(os.path.join(a.work, "out"), exist_ok=True)
    have = table()
    req = urllib.request.Request(modtext.STEAMDB, headers={"User-Agent": "RimArcho-modtext"})
    db = json.load(urllib.request.urlopen(req, timeout=600))["database"]
    miss = [k for k, v in db.items() if k.isdigit() and k not in have and any(t.get("tag") == "Mod" for t in v.get("tags", []))]
    rows = []
    for i in range(0, len(miss), 100):
        c = miss[i:i + 100]
        q = {"itemcount": len(c), **{f"publishedfileids[{j}]": x for j, x in enumerate(c)}}
        r = json.load(urllib.request.urlopen(DETAILS, urllib.parse.urlencode(q).encode(), timeout=60))
        for d in r["response"]["publishedfiledetails"]:
            if d.get("result") != 1:
                continue
            text = re.sub(r"\[/?[^\]]{1,200}\]|https?://\S+", " ", d.get("description") or "")
            needs = [(db.get(x) or {}).get("steamName") for x in (db.get(d["publishedfileid"], {}).get("dependencies") or {})]
            rows.append((d.get("lifetime_subscriptions") or 0, d["publishedfileid"], {
                "title": d.get("title"), "tags": [t["tag"] for t in d.get("tags", []) if t["tag"] != "Mod" and not re.match(r"1\.\d", t["tag"])],
                "needs": [x for x in needs if x][:6], "text": re.sub(r"\s+", " ", text)[:1500]}))
    rows.sort(key=lambda x: -x[0])
    keys = {}  # short keys: models copy 10-digit IDs badly
    for b in range(0, len(rows), SIZE):
        out = []
        for j, (_, ws, r) in enumerate(rows[b:b + SIZE], 1):
            k = f"{b // SIZE:03d}-{j}"
            keys[k] = ws
            out.append({"key": k, **r})
        save(os.path.join(a.work, "in", f"t{b // SIZE:03d}.json"), out)
    save(os.path.join(a.work, "key.json"), keys)
    names, subs = vocabulary()
    lines = "\n".join(f"- {k} ({n}): " + ", ".join(i for i, p in subs if p == k) for k, n in names.items())
    with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "prompt.md"), encoding="utf8") as f:
        prompt = f.read()
    with open(os.path.join(a.work, "PROMPT.md"), "w", encoding="utf8", newline="\n") as f:
        f.write(prompt.rstrip() + "\n" + lines + "\n")
    print(f"{len(miss)} Mods without tags, {len(rows)} readable, {(len(rows) + SIZE - 1) // SIZE} files")


def answers(work):
    """Every answer, and what is wrong with it."""
    names, subs = vocabulary()
    ok = set(names) | {i for i, _ in subs}
    keys, got, bad = load(os.path.join(work, "key.json")), {}, []
    for f in sorted(glob.glob(os.path.join(work, "out", "t*.json"))):
        got.update(load(f))
    for k in keys:
        if k not in got:
            bad.append(f"{k}: no answer")
    for k, v in got.items():
        if k not in keys:
            bad.append(f"{k}: not asked")
        elif len(v) > 3 or len(set(v)) != len(v) or any(t not in ok for t in v):
            bad.append(f"{k}: {v}")
    return keys, got, bad


def check(a):
    keys, got, bad = answers(a.work)
    print("\n".join(bad))
    print(f"{len(got)} of {len(keys)} answered, {len(bad)} problems, {sum(not v for v in got.values())} without a tag")


def merge(a):
    keys, got, bad = answers(a.work)
    if bad:
        sys.exit(f"{len(bad)} problems: run check first")
    t = table()
    before = len(t)
    for k, v in got.items():
        t.setdefault(keys[k], ",".join(v))
    body = "".join(f"{i}:{t[i]}\n" for i in sorted(t, key=int)).encode()
    with open(TABLE, "wb") as f, gzip.GzipFile("", "wb", 9, f, mtime=0) as z:
        z.write(body)
    print(f"{before} -> {len(t)} Mods in {TABLE}")


p = argparse.ArgumentParser()
p.add_argument("step", choices=["plan", "check", "merge"])
p.add_argument("--work", required=True)
a = p.parse_args()
{"plan": plan, "check": check, "merge": merge}[a.step](a)

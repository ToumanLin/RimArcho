"""Suggested Mod names and summaries (07 §6.1, research 2026-12-11_mod-text-translation.md):
the weekly increment of data/modtext/. The model runs are Claude subagents in a session on
the maintainer's subscription, not API calls: this script prepares their input and merges
their output. README.md beside it gives the Friday steps.

    python scripts/modtext/modtext.py plan   --work <dir> [--steamdb <steamDB.json>] [--limit N]
    python scripts/modtext/modtext.py explain --work <dir>
    python scripts/modtext/modtext.py jkr    --work <dir>
    python scripts/modtext/modtext.py merge  --work <dir>

plan     lists the English-language Workshop Mods (RimSort's steamDB, tag Mod), reads their
         title and description from Steam's keyless GetPublishedFileDetails, and writes
         <work>/batches/bNNNN.json (50 each) for the new ones and those whose text hash
         changed since data/modtext/sources.json; also <work>/gone.json (removed, hidden or
         opted out) and <work>/details.json (the hashes, for merge).
explain  writes <work>/explain/eNNNN.json (20 each) for merged Mods whose zh name kept the
         Latin title and have no explanatory name yet (pass 2, explain.md); after a merge.
merge    reads <work>/out/*.json (pass 1, prompt.md) and <work>/explain-out/*.json (pass 2),
         checks them, puts the community names of data/modtext/build/community-zh.json
         (community.py) on the zh entries, makes zh-TW from zh (OpenCC s2twp and
         data/modtext/build/zhtw-post.json), applies data/modtext/overrides.json and
         optout.txt, and rewrites data/modtext/<lang>.json and sources.json. Run it again
         after the explain pass and after pass 3.
jkr      writes <work>/jkr/jNNNN.json (15 each) for planned Mods with a zh entry but no ja, ko
         or ru entry (pass 3, prompt-jkr.md: the three languages from the title, the text and
         the zh entry); answers go to <work>/jkr-out/ under the same names. After a merge.

Needs Python 3.11+ and `pip install opencc` (merge only).
"""
import argparse, glob, hashlib, json, os, re, sys, time, urllib.parse, urllib.request
from datetime import date

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
DATA = os.path.join(ROOT, "data", "modtext")
HERE = os.path.dirname(os.path.abspath(__file__))
LANGS = ["zh", "zh-TW", "ja", "ko", "ru"]
JKR = ["ja", "ko", "ru"]  # pass 3 (prompt-jkr.md), made from the zh entries
MODEL = "claude-sonnet-5-5"
MODELS = {"ja": "muse-ember-1.1", "ko": "muse-ember-1.1", "ru": "muse-ember-1.1"}  # the first full run's model
# a summary must be in its language's script (a pass 3 answer in English or Chinese is dropped)
SCRIPT = {"ja": re.compile(r"[\u3040-\u30ff]"), "ko": re.compile(r"[\uac00-\ud7a3]"), "ru": re.compile(r"[\u0400-\u04ff]")}
STEAMDB = "https://raw.githubusercontent.com/RimSort/Steam-Workshop-Database/main/steamDB.json"
DETAILS = "https://api.steampowered.com/ISteamRemoteStorage/GetPublishedFileDetails/v1/"
# a title or description in another script is not an English Mod (pass 1 translates English)
NONLATIN = re.compile(r"[\u0400-\u04ff\u3040-\u30ff\u3400-\u9fff\uac00-\ud7af]")
CJK = re.compile(r"[\u3400-\u9fff]")
# words only Chinese uses, found in Japanese output (pilot §9.2): such a ja entry is dropped
JA_LEAK = ["\u539f\u7248", "\u8865\u4e01", "\u88dc\u4e01", "\u5f02\u79cd\u4eba", "\u7570\u7a2e\u4eba", "\u6b96\u6c11\u8005", "\u6a21\u7ec4", "\u87fe\u870d\u4eba"]
CAP = {"zh": 72, "zh-TW": 72, "ja": 72, "ko": 84, "ru": 192}  # summary length cap + 20%


def src_hash(title, desc):
    return hashlib.sha256(((title or "") + "\n" + (desc or "")).encode("utf-8")).hexdigest()[:16]


def clean(s):
    s = re.sub(r"\[img\].*?\[/img\]", "", s or "", flags=re.S | re.I)
    s = re.sub(r"https?://\S+", "", s)
    s = re.sub(r"\[/?[^\]]{0,80}\]", "", s)
    return re.sub(r"\s+", " ", s).strip()


def load(path, default):
    try:
        with open(path, encoding="utf-8") as f:
            return json.load(f)
    except FileNotFoundError:
        return default


def optouts():
    try:
        with open(os.path.join(DATA, "optout.txt"), encoding="utf-8") as f:
            return {l.split("#")[0].strip() for l in f if l.split("#")[0].strip()}
    except FileNotFoundError:
        return set()


def get_details(ids):
    out = {}
    for i in range(0, len(ids), 100):
        chunk = ids[i:i + 100]
        data = {"itemcount": len(chunk)}
        for j, x in enumerate(chunk):
            data[f"publishedfileids[{j}]"] = x
        for attempt in range(4):
            try:
                req = urllib.request.Request(DETAILS, data=urllib.parse.urlencode(data).encode(), headers={"User-Agent": "RimArcho-modtext"})
                r = json.load(urllib.request.urlopen(req, timeout=60))
                for d in r["response"]["publishedfiledetails"]:
                    out[d["publishedfileid"]] = d
                break
            except Exception:
                time.sleep(5 * (attempt + 1))
        print(f"\rdetails {min(i + 100, len(ids))}/{len(ids)}", end="", file=sys.stderr)
    print(file=sys.stderr)
    return out


def plan(a):
    os.makedirs(os.path.join(a.work, "batches"), exist_ok=True)
    if a.steamdb:
        db = load(a.steamdb, {})
    else:
        db = json.load(urllib.request.urlopen(urllib.request.Request(STEAMDB, headers={"User-Agent": "RimArcho-modtext"}), timeout=600))
    ids = [k for k, v in db["database"].items() if k.isdigit() and any(t.get("tag") == "Mod" for t in v.get("tags", []))]
    sources = load(os.path.join(DATA, "sources.json"), {})
    out = optouts()
    det = get_details(ids)
    todo, gone, hashes = [], sorted(i for i in sources if i in out), {}
    for i in ids:
        d = det.get(i)
        if not d or d.get("result") != 1 or d.get("visibility", 0) != 0:
            if i in sources:
                gone.append(i)
            continue
        title, desc = d.get("title") or "", d.get("description") or ""
        if i in out or NONLATIN.search(title + desc[:600]) or len(clean(desc)) < 40:
            continue
        h = src_hash(title, desc)
        hashes[i] = {"h": h, "subs": d.get("lifetime_subscriptions", 0)}
        if sources.get(i) != h:
            todo.append({"id": i, "title": title, "text": clean(desc)[:1500]})
    todo.sort(key=lambda x: -hashes[x["id"]]["subs"])
    if a.limit:
        todo = todo[:a.limit]
    for n in range(0, len(todo), 50):
        with open(os.path.join(a.work, "batches", "b%04d.json" % (n // 50)), "w", encoding="utf-8") as f:
            json.dump(todo[n:n + 50], f, ensure_ascii=False, indent=1)
    json.dump(sorted(set(gone)), open(os.path.join(a.work, "gone.json"), "w", encoding="utf-8"))
    json.dump(hashes, open(os.path.join(a.work, "details.json"), "w", encoding="utf-8"))
    print(f"{len(ids)} Mods, {len(hashes)} English, {len(todo)} new or changed in {(len(todo) + 49) // 50} batches, {len(set(gone))} to drop")


def read_lang(lang, d=None):
    f = load(os.path.join(d or DATA, lang + ".json"), {"mods": {}})
    return f.get("mods", {})


def write_lang(lang, mods, d=None):
    head = {"version": 1, "lang": lang, "model": MODELS.get(lang, MODEL), "date": date.today().isoformat(),
            "licence": "CC BY 4.0 for the summaries and translations (RimArcho modtext); Mod names belong to their authors. Machine translation, not the authors' text.",
            "source": "https://steamcommunity.com/sharedfiles/filedetails/?id=<id>"}
    lines = [json.dumps(k) + ":" + json.dumps(mods[k], ensure_ascii=False, separators=(",", ":")) for k in sorted(mods, key=int)]
    body = json.dumps(head, ensure_ascii=False, separators=(",", ":"))[:-1] + ',"mods":{\n' + ",\n".join(lines) + "\n}}\n"
    with open(os.path.join(d or DATA, lang + ".json"), "w", encoding="utf-8", newline="\n") as f:
        f.write(body)


def explain(a):
    d = os.path.join(a.work, "explain")
    os.makedirs(d, exist_ok=True)
    zh = read_lang("zh")
    ja, ko, ru = (read_lang(l) for l in JKR)
    batches = {}
    for f in glob.glob(os.path.join(a.work, "batches", "b*.json")):
        for it in load(f, []):
            batches[it["id"]] = it
    items = []
    for i, e in zh.items():
        if CJK.search(e.get("n", "")) or e.get("x") or i not in batches:
            continue
        items.append({"id": i, "title": batches[i]["title"], "text": batches[i]["text"],
                      "literal": {"zh": e["n"], "ja": ja.get(i, {}).get("n", ""), "ko": ko.get(i, {}).get("n", ""), "ru": ru.get(i, {}).get("n", "")}})
    for n in range(0, len(items), 20):
        json.dump(items[n:n + 20], open(os.path.join(d, "e%04d.json" % (n // 20)), "w", encoding="utf-8"), ensure_ascii=False, indent=1)
    print(f"{len(items)} names for pass 2 in {(len(items) + 19) // 20} batches")


def jkr(a):
    """Pass 3 input: <work>/jkr/jNNNN.json (15 each) for the planned Mods with a zh entry and
    no ja, ko or ru entry yet; run after a merge, then merge again."""
    d = os.path.join(a.work, "jkr")
    os.makedirs(d, exist_ok=True)
    zh = read_lang("zh")
    have = [read_lang(l) for l in JKR]
    batches = {}
    for f in glob.glob(os.path.join(a.work, "batches", "b*.json")):
        for it in load(f, []):
            batches[it["id"]] = it
    ids = [i for i in batches if i in zh and not all(i in h for h in have)]
    for n in range(0, len(ids), 15):
        items = [{"i": p, "id": i, "title": batches[i]["title"], "desc": (batches[i]["text"] or "")[:800],
                  "zh_name": zh[i].get("c") or zh[i]["n"], "zh_summary": zh[i].get("s", "")} for p, i in enumerate(ids[n:n + 15], 1)]
        json.dump(items, open(os.path.join(d, "j%04d.json" % (n // 15)), "w", encoding="utf-8"), ensure_ascii=False, indent=1)
    print(f"{len(ids)} Mods for pass 3 in {(len(ids) + 14) // 15} batches")


def merge(a):
    import opencc
    cc = opencc.OpenCC("s2twp")
    post = load(os.path.join(DATA, "build", "zhtw-post.json"), [])

    def tw(s):
        s = cc.convert(s or "")
        for x, y in post:
            s = s.replace(x, y)
        return s

    mods = {l: read_lang(l) for l in LANGS}
    sources = load(os.path.join(DATA, "sources.json"), {})
    hashes = load(os.path.join(a.work, "details.json"), {})
    problems = []
    for f in sorted(glob.glob(os.path.join(a.work, "out", "*.json"))):
        try:
            arr = load(f, [])
        except json.JSONDecodeError:
            problems.append(f"{os.path.basename(f)}: not JSON")
            continue
        for o in arr:
            i = o.get("id", "")
            if not i.isdigit():
                continue
            for l in JKR:
                mods[l].pop(i, None)  # a new or changed Mod: pass 3 makes it again from the new zh
            for l in ("zh",):
                e = o.get(l) or {}
                n, s = (e.get("name") or "").strip(), (e.get("summary") or "").strip()
                if not n:
                    problems.append(f"{i} {l}: no name")
                    mods[l].pop(i, None)
                    continue
                if l == "ja" and any(w in n + s for w in JA_LEAK):
                    problems.append(f"{i} ja: Chinese words")
                    mods[l].pop(i, None)
                    continue
                if len(s) > CAP[l]:
                    problems.append(f"{i} {l}: summary over the cap")
                v = {"n": n}
                if s:
                    v["s"] = s
                mods[l][i] = v  # a changed Mod's old explanatory name goes: pass 2 makes it again
            if "zh" in mods and i in mods["zh"]:
                z = mods["zh"][i]
                mods["zh-TW"][i] = {k: tw(v) for k, v in z.items()}
            if i in hashes:
                sources[i] = hashes[i]["h"]
    for f in sorted(glob.glob(os.path.join(a.work, "explain-out", "*.json"))):
        for o in load(f, []):
            i = o.get("id", "")
            for l, x in (o.get("explain") or {}).items():
                x = (x or "").strip()
                if l in mods and i in mods[l] and x and x != mods[l][i]["n"]:
                    if l == "ja" and any(w in x for w in JA_LEAK):
                        continue
                    mods[l][i]["x"] = x
            if i in mods["zh"] and mods["zh"][i].get("x"):
                mods["zh-TW"][i]["x"] = tw(mods["zh"][i]["x"])
    # pass 3 (prompt-jkr.md): ja, ko and ru from the title, the text and the zh entry; an answer
    # file pairs with its input file by name, items by position
    for f in sorted(glob.glob(os.path.join(a.work, "jkr-out", "*.json"))):
        try:
            arr, inp = load(f, []), load(os.path.join(a.work, "jkr", os.path.basename(f)), [])
        except json.JSONDecodeError:
            problems.append(f"jkr {os.path.basename(f)}: not JSON")
            continue
        for o in arr:
            p = o.get("i") if isinstance(o, dict) else None
            if not isinstance(p, int) or not 1 <= p <= len(inp):
                continue
            i = inp[p - 1]["id"]
            for l in JKR:
                e = o.get(l) or {}
                n, s, x = ((e.get(k) or "").strip() for k in ("name", "summary", "explain"))
                if not n or s and not SCRIPT[l].search(s) or l == "ja" and any(w in n + s for w in JA_LEAK):
                    problems.append(f"{i} {l}: no name, or not in {l}")
                    continue
                if len(s) > CAP[l]:
                    problems.append(f"{i} {l}: summary over the cap")
                v = {"n": n}
                if s:
                    v["s"] = s
                if x and x != n:
                    v["x"] = x
                mods[l][i] = v
    # community names (community.py): the name a Chinese translation pack uses wins over the
    # machine name, credited to the pack; zh-TW gets it through OpenCC like the rest
    comm = load(os.path.join(DATA, "build", "community-zh.json"), {})
    out = optouts()
    for i, e in mods["zh"].items():
        for k in ("c", "cg", "cp"):
            e.pop(k, None)
        c = comm.get(i)
        if c and ("pack:" + c.get("p", "") in out or c.get("g") and "group:" + c["g"] in out):
            c = None  # the group or pack asked to be left out
        if c and c.get("c") and c.get("p"):
            name = c["c"]
            # the pack's name, with what the maintainer's rules add (rules.md N2, N4): the machine
            # name that only adds an author's prefix to it, or that puts its part into the
            # series' own form (the pack's `——` part as the machine's ` - ` part)
            n = e.get("n", "")
            part = re.split(r"\s*——\s*", name)
            if n != name and (name in n or len(part) == 2 and n.endswith(" - " + part[1])):
                name = n
            e["c"], e["cp"] = name, c["p"]
            if c.get("g"):
                e["cg"] = c["g"]
    # corrections accepted from players and the maintainer win (zh before zh-TW is made from it);
    # a corrected name that is not built on the pack's name drops the pack's credit
    over = load(os.path.join(DATA, "overrides.json"), {})
    def correct(l):
        for i, v in over.get(l, {}).items():
            e = mods[l].get(i)
            if e is None:
                continue
            e.update({k: v[k] for k in ("n", "s", "x", "c") if k in v})
            if "n" in v and e.get("c") and "c" not in v:
                if e["c"] in v["n"] or e["c"] == v["n"]:
                    e["c"] = v["n"]
                else:
                    for k in ("c", "cg", "cp"):
                        e.pop(k, None)
            for k in ("n", "s", "x"):
                if k in e and e[k] == "" and k != "n":
                    e.pop(k)
    correct("zh")
    # zh-TW is zh through OpenCC and zhtw-post.json, rebuilt whole on every merge so a fix to
    # either reaches every entry
    mods["zh-TW"] = {i: {k: (v if k == "cp" else tw(v)) for k, v in e.items()} for i, e in mods["zh"].items()}
    correct("zh-TW")
    drop = {x for x in out if x.isdigit()} | set(load(os.path.join(a.work, "gone.json"), []))
    for l in mods:
        for i in drop:
            mods[l].pop(i, None)
        write_lang(l, mods[l])
    for i in drop:
        sources.pop(i, None)
    with open(os.path.join(DATA, "sources.json"), "w", encoding="utf-8", newline="\n") as f:
        f.write("{\n" + ",\n".join(json.dumps(k) + ":" + json.dumps(sources[k]) for k in sorted(sources, key=int)) + "\n}\n")
    with open(os.path.join(a.work, "problems.txt"), "w", encoding="utf-8") as f:
        f.write("\n".join(problems) + "\n")
    print({l: len(mods[l]) for l in mods}, f"{len(problems)} problems in {os.path.join(a.work, 'problems.txt')}")


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("step", choices=["plan", "explain", "jkr", "merge"])
    p.add_argument("--work", required=True)
    p.add_argument("--steamdb")
    p.add_argument("--limit", type=int, default=0)
    a = p.parse_args()
    {"plan": plan, "explain": explain, "jkr": jkr, "merge": merge}[a.step](a)

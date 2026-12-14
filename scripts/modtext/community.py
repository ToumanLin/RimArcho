"""Chinese community names (research docs/research/2026-12-11_mod-text-translation.md §10):
the names Chinese translation packs give the Mods they translate, with the pack and group to
credit. A community name wins over the machine name in zh and zh-TW (merge); the machine
name stays as a second name search finds.

    python -I scripts/modtext/community.py <research data dir>

The research data dir holds what the community-names research read (2026-12-14):
names.json (translationmap's original Mod -> zh packs, with names taken from pack titles),
zh_packs.json (each pack's title, subscribers, creator, the "Chinese name" line of its
description and whether the largest translation group made it), zh_descnames.json and zh_merged.csv (one name per Mod), and, when present, zh_extra.json: names
that series packs' descriptions pair with each Mod's title and names of packs found through the group's
authors, used only when the pack is the group's (2026-12-14, {"<Workshop ID>": {"c", "p", "group", "src": "series" | "author"}}). It
writes data/modtext/build/community-zh.json: {"<Workshop ID>": {"c": name, "g": group or "",
"p": pack Workshop ID, "src": "desc" | "title" | "series" | "author"}}. A name of the
research's own merge wins over an extra one.

Only packs that translate one Mod give names (a series pack's name is the series'). Names
the extraction got wrong in the research's checks (a word of the licence, a translator's
nickname, a word of the pack title that is not the name) are dropped by the stop list of
data/modtext/build/community-stop.json; a name that is not Chinese at all is dropped too.
That file also holds the group's name and the endings cut from names. Names of one-person packs
that the phase 2 judge found no better than the machine name are dropped by community-drop.json.
"""
import csv, json, os, re, sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
OUT = os.path.join(ROOT, "data", "modtext", "build", "community-zh.json")
CONF = json.load(open(os.path.join(ROOT, "data", "modtext", "build", "community-stop.json"), encoding="utf-8"))
HAN = re.compile(r"[\u3400-\u9fff]")
STOP = set(CONF["stop"])  # words the extraction took for names (research checks, 2026-12-14)
TAIL = re.compile(CONF["tail"])


def main(d):
    names = json.load(open(os.path.join(d, "names.json"), encoding="utf-8"))["zh"]
    packs = json.load(open(os.path.join(d, "zh_packs.json"), encoding="utf-8"))
    rows = list(csv.DictReader(open(os.path.join(d, "zh_merged.csv"), encoding="utf-8-sig")))
    out, dropped = {}, []
    for r in rows:
        mid, name = r["id"], TAIL.sub("", r["community"]).strip()
        if name in STOP or not HAN.search(name):
            dropped.append(f"{mid} {r['orig']}: {name}")
            continue
        cand = []
        if r["source"] == "pack description":
            cand = [p["pack"] for p in names[mid]["packs"]
                    if TAIL.sub("", packs.get(p["pack"], {}).get("desc_name") or "").strip() == name]
        if not cand:
            cand = [p["pack"] for p in names[mid]["community"] if TAIL.sub("", p["name"]).strip() == name]
        if not cand:
            cand = [p["pack"] for p in names[mid]["packs"]]
        pack = max(cand, key=lambda p: packs.get(p, {}).get("subs", 0))
        out[mid] = {"c": name, "g": CONF["group"] if packs.get(pack, {}).get("group_rim") else "",
                    "p": pack, "src": "desc" if r["source"] == "pack description" else "title"}
    extra = os.path.join(d, "zh_extra.json")
    if os.path.exists(extra):
        for mid, v in json.load(open(extra, encoding="utf-8")).items():
            # only the group's packs: a one-person pack found this way names Mods no better than
            # the machine (maintainer, 2026-12-14)
            if mid in out or v["c"] in STOP or not v["group"]:
                continue
            out[mid] = {"c": v["c"], "g": CONF["group"] if v["group"] else "", "p": v["p"], "src": v["src"]}
    screened = os.path.join(ROOT, "data", "modtext", "build", "community-drop.json")
    if os.path.exists(screened):  # one-person packs' names no better than the machine's (phase 2 judge)
        for mid in json.load(open(screened, encoding="utf-8"))["drop"]:
            if mid in out and not out[mid]["g"]:
                dropped.append(f"{mid}: {out.pop(mid)['c']} (screened)")
    lines = [json.dumps(k) + ":" + json.dumps(out[k], ensure_ascii=False, separators=(",", ":")) for k in sorted(out, key=int)]
    with open(OUT, "w", encoding="utf-8", newline="\n") as f:
        f.write("{\n" + ",\n".join(lines) + "\n}\n")
    sys.stdout.reconfigure(encoding="utf-8")
    print(f"{len(out)} names, {sum(1 for v in out.values() if v['g'])} credited to {CONF['group']}, {len(dropped)} dropped:")
    print("\n".join(dropped))


if __name__ == "__main__":
    main(sys.argv[1])

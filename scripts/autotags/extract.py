"""Research prototype (2026-12-11, docs/research/2026-12-11_auto-mod-tags.md).

Reads a COPY of a RimArcho store (archo.db) and writes one JSON line per Mod with the
content facts the store keeps: Def types and counts, ThingDef fields and parents, Harmony
patch targets, assembly type names, content kinds, About.xml description (read from the Mod
folder, About/About.xml only), Steam Workshop tags (RimSort steamDB.json) and how many
HugsLib logs list the Mod (usage).

usage: python extract.py <archo-copy.db> <steamDB.json> <parsed-lean.jsonl.gz> <out.jsonl>
"""
import collections, gzip, json, os, re, sqlite3, sys
import xml.etree.ElementTree as ET

db, steamdb, logs, out = sys.argv[1:5]
c = sqlite3.connect(db)

usage = collections.Counter()
nlogs = 0
with gzip.open(logs, 'rt', encoding='utf8') as f:
    for line in f:
        r = json.loads(line)
        if r.get('status') != 'ok':
            continue
        nlogs += 1
        for m in r.get('mods') or []:
            usage[m['pkg'].lower()] += 1

steam = json.load(open(steamdb, encoding='utf8'))['database']

roots = {r[0]: r[1] for r in c.execute('select id, root from source')}
rows = c.execute('''select i.id, i.source_id, i.rel_path, i.real_path, s.package_id, s.name, s.kinds,
  s.workshop_id_declared, s.decl_blob, s.id, cs.game_mm, cs.def_set_id, cs.dll_set_id, cs.def_files, cs.patch_files
  from instance i join snapshot s on s.id=i.current_snapshot_id
  join content_state cs on cs.instance_id=i.id''').fetchall()

best = {}
for r in rows:
    (iid, src, rel, real, pkg, name, kinds, wsid, blob, sid, mm, dset, lset, dfiles, pfiles) = r
    pkg = (pkg or '').lower()
    if not pkg or pkg.startswith('ludeon.'):
        continue
    key = pkg
    score = (mm == '1.6', dfiles + pfiles)
    if key not in best or score > best[key][0]:
        best[key] = (score, r)

def requires(blob):
    try:
        d = json.loads(blob)
    except Exception:
        return []
    out = []
    lists = [d.get('dependencies') or []] + list((d.get('dependencies_by_version') or {}).values())
    for ds in lists:
        for x in ds or []:
            p = (x.get('package_id') or '').strip().lower()
            if p.endswith('_steam'):
                p = p[:-6]
            if p and p not in out:
                out.append(p)
    return out


def about_desc(path):
    for p in (os.path.join(path, 'About', 'About.xml'), os.path.join(path, 'about', 'about.xml')):
        try:
            t = ET.parse(p).getroot()
            d = t.find('description')
            return (d.text or '').strip() if d is not None else ''
        except Exception:
            continue
    return ''

n = 0
with open(out, 'w', encoding='utf8') as w:
    for key, (_, r) in best.items():
        (iid, src, rel, real, pkg, name, kinds, wsid, blob, sid, mm, dset, lset, dfiles, pfiles) = r
        path = real or os.path.join(roots.get(src, ''), rel)
        try:
            pub = json.loads(blob).get('published_file_id') or ''
        except Exception:
            pub = ''
        ws = wsid or pub or (rel if rel.isdigit() else '')
        defs = collections.Counter()
        things = []
        abstracts, terrains = {}, []
        for (dt, dn, nm, parent, abstract, cf) in c.execute(
                'select def_type, def_name, name, parent, abstract, content_fields from def_fact where set_id=?', (dset,)):
            if abstract:
                if nm and dt.endswith('ThingDef'):
                    fields = {}
                    if cf:
                        for fl in json.loads(cf).get('fields', []):
                            fields[fl['n']] = fl.get('v', True)
                    abstracts[nm] = {'p': parent, 'f': fields}
                continue
            defs[dt] += 1
            if dt == 'TerrainDef':
                terrains.append([dn, parent])
            if dt.endswith('ThingDef') or dt.endswith('ThingDef_AlienRace'):
                fields = {}
                if cf:
                    for fl in json.loads(cf).get('fields', []):
                        fields[fl['n']] = fl.get('v', True)
                things.append({'p': parent, 'f': fields, 'n': dn, 't': dt})
        harmony, types, dlls = [], [], 0
        if lset:
            harmony = [list(x) for x in c.execute(
                'select target_type, target_method from harmony_fact where set_id=?', (lset,))]
            types = [x[0] for x in c.execute('select type_name from type_fact where set_id=?', (lset,))]
            dlls = c.execute('select count(*) from assembly_fact where set_id=? and skipped=0', (lset,)).fetchone()[0]
        pfiles_names = [x[0] for x in c.execute(
            "select rel_path from snapshot_file where snapshot_id=? and (rel_path like 'patches/%' or rel_path like '%/patches/%') limit 200", (sid,))]
        st = steam.get(ws, {})
        rec = {
            'pkg': pkg, 'name': name, 'ws': ws, 'mm': mm, 'kinds': kinds,
            'def_files': dfiles, 'patch_files': pfiles,
            'defs': dict(defs), 'things': things, 'harmony': harmony, 'types': types[:4000], 'dlls': dlls,
            'patch_names': pfiles_names, 'abstracts': abstracts, 'terrains': terrains[:300], 'requires': requires(blob),
            'path': path, 'desc': about_desc(path)[:4000],
            'steam_tags': [t['tag'] for t in st.get('tags') or [] if not re.match(r'^\d', t['tag'])],
            'usage': usage.get(pkg, 0),
        }
        w.write(json.dumps(rec, ensure_ascii=False) + '\n')
        n += 1
print('mods', n, 'logs', nlogs, file=sys.stderr)

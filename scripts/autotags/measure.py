"""Coverage of tagger.py output: share of Mods with >= 1 tag, plain and weighted by how many
HugsLib logs list the Mod, by structural kind and by layer.  usage: python measure.py tags.jsonl"""
import collections, json, sys

L = [json.loads(l) for l in open(sys.argv[1], encoding='utf8')]


def kind(r):
    k = r['kinds']
    if r['ndefs']:
        return 'content'
    if k & 1:
        return 'code'
    if k & 2:
        return 'patches'
    if k & 4:
        return 'translation'
    if k & 8:
        return 'textures'
    return 'other'


def cov(rs, layer_max=9):
    n = len(rs)
    w = sum(r['usage'] for r in rs) or 1
    hit = [r for r in rs if any(t[1] <= layer_max for t in r['tags'])]
    return n, len(hit) / max(n, 1), sum(r['usage'] for r in hit) / w


print('all       n=%d  L1 %.1f%%  L1+2 %.1f%%  | usage-weighted L1 %.1f%% L1+2 %.1f%%' % (
    len(L), cov(L, 1)[1] * 100, cov(L)[1] * 100, cov(L, 1)[2] * 100, cov(L)[2] * 100))
by = collections.defaultdict(list)
for r in L:
    by[kind(r)].append(r)
for k, rs in sorted(by.items(), key=lambda x: -len(x[1])):
    print('%-11s n=%4d  L1 %5.1f%%  L1+2 %5.1f%%  | weighted L1 %5.1f%% L1+2 %5.1f%%' % (
        k, len(rs), cov(rs, 1)[1] * 100, cov(rs)[1] * 100, cov(rs, 1)[2] * 100, cov(rs)[2] * 100))
tc = collections.Counter(t[0] for r in L for t in r['tags'])
tl = collections.Counter((t[0], t[1]) for r in L for t in r['tags'])
print('tags per Mod: mean %.2f' % (sum(len(r['tags']) for r in L) / len(L)))
for t, n in tc.most_common():
    print('  %-12s %5d  (L1 %d, L2 %d)' % (t, n, tl[(t, 1)], tl[(t, 2)]))

// Can it run in the GUI (16 §2.4, §5; 16 §10 G29): the ranked list, an item's line and
// buttons, the confirmation asked in the item and the done lines an action leaves.
import { readFileSync } from 'node:fs';
import { createContext, runInContext } from 'node:vm';
import { test } from 'node:test';
import assert from 'node:assert/strict';

const js = readFileSync(new URL('../../internal/surface/gui/assets/js/screens.js', import.meta.url), 'utf8');
const part = (start, end) => js.slice(js.indexOf(start), js.indexOf(end, js.indexOf(start)));
function el(tag, cls = '', text = '') {
  const node = { tag, className: cls, textContent: text, children: [], dataset: {},
    append(...children) { this.children.push(...children); },
    prepend(...children) { this.children.unshift(...children); },
  };
  node.classList = { add(...names) { node.className += ' ' + names.join(' '); }, toggle() {}, remove() {} };
  Object.defineProperty(node, 'innerHTML', { set() { node.children = []; } });
  return node;
}
// the context's arrays are another realm's: compare them as plain data
const plain = (x) => JSON.parse(JSON.stringify(x));
const all = (node) => [node, ...node.children.flatMap(all)];
const buttons = (node) => all(node).filter((n) => n.tag === 'button');
const freshN = () => ({ data: null, cols: [[], []], cur: [0, 0], at: ['', ''], col: 0, open: new Set(), els: [[], []],
  more: false, done: [], batch: 0, before: null, ready: false, ask: null, others: false, env: '', plan: 0 });

function cardContext(calls) {
  const context = createContext({ el, N: { ...freshN(), data: { items: [{ id: 'run1', section: 4, actions: [{ kind: 'game-log' }] }] } }, T: (s) => s, Tf: (s, ...a) => s.replace(/%[ds]/g, () => a.shift()),
    SEC_BEFORE: 1, SEC_HINT: 3, SEC_RUN: 4, SEC_STATUS: [4, 2, 2, -1], SEC_ICON: ["err", "warnFill", "warn", "hint"], SEC_HIC: ["err", "warn", "soft", "quiet"], icon: {}, visTip: (n) => n, focusButtons: (it, sel) => calls.push(['focus', sel]),
    archo: {}, statusIcon: () => '', needText: (tag, cls, text) => el(tag, cls, text), needParts: () => el('ul'),
    evidenceMark: () => el('div', 'ev-line'), reportMark: (o) => { const b = el('button', 'icon report-mark'); b.report = o; return b; }, linkBlock: () => el('div'), jumpTo: (id) => calls.push(['jump', id]),
    setCur() {}, snapshot: () => calls.push(['snapshot']), doAction: (a, o) => calls.push(['do', a.kind, o]),
    runAction: (it, a, here) => calls.push(['run', a.kind, here]), actionWrite: (a) => a.kind,
    confirmYes: () => calls.push(['yes']), drawNeeds: () => calls.push(['draw']),
    reply: (r) => { if (r == null) throw new Error('nothing back'); return r; },
    button: (label, key, run, cls = '', write) => { const b = el('button', `btn ${cls}`, label); b.onclick = run; b.key = key; if (write) b.dataset.envWrite = write; return b; },
  });
  runInContext(part('function needCard(', '// markNeeds moves') + part('function confirmRow(', 'function confirmYes(') +
    '\nglobalThis.needCard = needCard;', context);
  return context;
}

const choice = { id: 'n1', kind: 'mod.incompatible', text: 'A and B cannot run together', section: 0, status: 1, runErrors: 3,
  evidence: { kind: 'declared', label: 'declared by the mod' },
  actions: [{ kind: 'choose-disable', key: 'space', label: 'disable one', options: [{ label: 'disable A' }, { label: 'disable B' }] },
    { kind: 'problem', key: 'enter', label: 'details' }],
  related: [{ id: 'r1', text: 'related: B needs A' }, { id: 'run1', text: 'in the last run: A — 3 errors' }] };

test('every action is a button at the foot, one per option of a choice, none behind ⋯', () => {
  const calls = [];
  const row = cardContext(calls).needCard(choice, 0, 0);
  const foot = row.children.find((n) => n.className === 'need-foot');
  assert.ok(foot, 'the buttons sit in the foot');
  assert.ok(foot.children.some((n) => n.className === 'ev-line'), 'the evidence shares the foot');
  // the flag (16 §2.4): last on the foot, about this item; no data behind it, so no Mod
  const flag = foot.children.at(-1);
  assert.equal(flag.className, 'icon report-mark');
  assert.deepEqual(plain(flag.report), { finding: 'n1', mod: '', suspect: '' });
  const bs = buttons(foot).filter((b) => b !== flag);
  assert.deepEqual(bs.map((b) => b.textContent), ['disable A', 'disable B', 'details']);
  assert.ok(!bs.some((b) => /more/.test(b.className)));
  assert.ok(bs.slice(0, 2).every((b) => b.className.includes('option') && !b.className.includes('primary')), 'no option is the default');
  bs[1].onclick();
  assert.deepEqual(calls.slice(-2), [['snapshot'], ['do', 'choose-disable', 1]]);
  bs[2].onclick();
  assert.deepEqual(calls.at(-1), ['run', 'problem', true]);
  // a related item of the list is a link to it; the last run's errors open in the game log
  const [rel, run] = buttons(row).filter((b) => b.className === 'need-rel');
  assert.equal(rel.textContent, '→ related: B needs A');
  rel.onclick({ stopPropagation() {} });
  assert.deepEqual(calls.at(-1), ['jump', 'r1']);
  run.onclick({ stopPropagation() {} });
  assert.deepEqual(calls.at(-1), ['run', 'game-log', undefined]);
  // the item's one line: the last run's count and the first action; a choice says choose
  // and puts the focus on the options
  const quick = all(row).find((n) => n.className === 'need-quick');
  assert.equal(all(quick).find((n) => n.className === 'num').textContent, '×3');
  const [q] = buttons(quick);
  assert.equal(q.textContent, 'choose');
  q.onclick({ stopPropagation() {} });
  assert.deepEqual(calls.at(-1), ['focus', '.need-foot .btn']);
});

test('a confirmation is asked in the item, in place of its buttons', () => {
  const calls = [];
  const context = cardContext(calls);
  const remove = { kind: 'textures-clean', key: 'C', label: 'remove the converted textures', confirm: 'press C again', warn: 'the DDS are deleted' };
  const it = { id: 'n2', kind: 'texture.stale', text: 'X changed', section: 0, actions: [remove] };
  context.N.ask = { id: 'n2', act: remove };
  const row = context.needCard(it, 0, 0);
  assert.ok(!row.children.some((n) => n.className === 'need-foot'));
  const box = row.children.find((n) => n.className === 'need-confirm');
  assert.equal(box.children[0].textContent, 'the DDS are deleted');
  const [yes, no] = buttons(box);
  assert.equal(yes.textContent, remove.label); assert.ok(yes.className.includes('primary')); assert.equal(yes.key, 'enter');
  assert.equal(no.key, 'esc');
  yes.onclick(); assert.deepEqual(calls.at(-1), ['yes']);
  no.onclick(); assert.equal(context.N.ask, null);
  // an item from the replacement library: the flag also knows its Mod
  const data = context.needCard({ id: 'n4', kind: 'mod.replaced', text: 'A has a maintained replacement', dataMod: 'a.pkg', section: 0, actions: [] }, 0, 2);
  assert.deepEqual(plain(data.children.find((n) => n.className === 'need-foot').children.at(-1).report), { finding: 'n4', mod: 'a.pkg', suspect: '' });
  // a high security item: "report suspicious mod…" is in the flag's menu, not a button
  const sec = context.needCard({ id: 'n5', kind: 'mod.security', text: 'A runs a downloader', section: 0,
    actions: [{ kind: 'report-suspect', key: 'R', label: 'send for review', refs: ['ws:123'] }] }, 0, 3);
  const secFoot = sec.children.find((n) => n.className === 'need-foot');
  assert.deepEqual(plain(secFoot.children.at(-1).report), { finding: 'n5', mod: '', suspect: 'ws:123' });
  assert.ok(!buttons(secFoot).some((b) => b.textContent === 'send for review'));
  // another item's card keeps its buttons
  assert.ok(context.needCard({ ...it, id: 'n3' }, 0, 1).children.some((n) => n.className === 'need-foot'));
});

function layoutContext() {
  // the status line: what a sort said, with its undo link
  const status = { childNodes: [{ nodeName: '#text', textContent: 'sorted, 2 moved ' }, { nodeName: 'A', textContent: 'undo' }],
    querySelector: (s) => (s === 'a' ? {} : null) };
  const context = createContext({ N: freshN(), S: { live: null, board: { env: 'e' } }, T: (s) => s, reply: (r) => { if (r == null) throw new Error('nothing back'); return r; }, SEC_START: 0, SEC_BEFORE: 1, SEC_HINT: 3, SEC_RUN: 4, SEC_STATUS: [4, 2, 2, -1], SEC_ICON: ["err", "warnFill", "warn", "hint"], SEC_HIC: ["err", "warn", "soft", "quiet"],
    $: (s) => (s === '#status' ? status : s === '#screen' ? { dataset: {} } : null) });
  context.status = status;
  runInContext(part('// railItem:', 'export async function needs(') +
    part('function snapshot(', 'async function undoDone(') +
    part('export async function needs(', '// snapshot:').replace('export ', '') +
    '\nObject.assign(globalThis, { orderNeeds, snapshot, actionDone, settleDone, undoBatch, needs });', context);
  return context;
}

test('the list holds the counted sections, and the uncounted ones when open; the run, memory that fits, merged and other pages\' items are left out', () => {
  const c = layoutContext();
  c.N.data = { items: [{ id: 'x', section: 0 }, { id: 'm', section: 0, into: 'x' }, { id: 'q', section: 1 }, { id: 'v', section: 2 },
    { id: 'h', section: 3, status: -1 }, { id: 'mem', section: 3, kind: 'memory.capacity' }, { id: 'r', section: 4 }, { id: 'e', section: 5 }] };
  c.orderNeeds();
  assert.deepEqual(plain(c.N.cols.map((col) => col.map((x) => x.id))), [['x', 'q'], []]);
  c.N.more = true;
  c.orderNeeds();
  assert.deepEqual(plain(c.N.cols[0].map((x) => x.id)), ['x', 'q', 'v', 'h'], 'the row opened both uncounted sections');
  // memory the system cannot reserve is an item the game cannot start with
  c.N.data.items.unshift({ id: 'mem0', section: 0, kind: 'memory.capacity' });
  c.orderNeeds();
  assert.equal(c.N.cols[0][0].id, 'mem0');
});

test('what an action resolves stays as a done line where it was, with undo on the latest batch', () => {
  const c = layoutContext();
  c.N.data = { items: [
    { id: 'a', kind: 'dep.missing', group: 1, section: 0, text: 'Lib is missing' },
    { id: 'b', kind: 'order.violated', group: 0, section: 0, title: '7 mods are out of order' },
    { id: 'c', kind: 'dep.inactive', group: 1, section: 0, text: 'Core is not enabled' },
    { id: 'r', kind: 'log', group: 3, section: 4, text: 'A — 3 errors' }] };
  c.N.env = 'e'; // the page was read for this game
  c.orderNeeds();
  c.snapshot();
  // the action is still running: a refresh in between leaves the snapshot alone
  const after = { items: [{ id: 'b2', kind: 'order.violated', group: 0, section: 0, title: '6 mods are out of order' },
    { id: 'c', kind: 'dep.inactive', group: 1, section: 0, text: 'Core is not enabled' }, { id: 'r', kind: 'log', group: 3, section: 4 }] };
  c.api = { Needs: async () => after };
  c.beginPageRead = () => ({ fail() {}, current: () => true, finish() {} });
  c.drawNeeds = () => {};
  return c.needs(true).then(async () => {
    assert.equal(c.N.done.length, 0);
    assert.ok(c.N.before, 'still waiting for the action');
    // the action said what it did; a background check then put its own words in the
    // status line: the done line keeps the action's
    c.actionDone({ text: 'enabled Lib', undo: true });
    c.status.childNodes = [{ nodeName: '#text', textContent: 'analysis finished' }];
    c.status.querySelector = () => null;
    await c.needs(true);
    // a vanished; b became b2 (same kind: changed, not done); c is still there
    assert.deepEqual(plain(c.N.done.map((d) => [d.id, d.text, d.title, d.undo])), [['a', 'enabled Lib', 'Lib is missing', true]]);
    assert.equal(c.undoBatch(), c.N.done[0].batch);
    assert.deepEqual(plain(c.N.cols[0].map((x) => x.id)), ['a', 'b2', 'c'], 'the done line keeps its place');
    // leaving the page clears them
    await c.needs(false);
    assert.equal(c.N.done.length, 0);
  });
});

test('a sort, which says nothing back, takes the status line as it is when the sort ends', () => {
  const c = layoutContext();
  c.N.data = { items: [{ id: 'b', kind: 'order.violated', group: 0, section: 0, title: '7 mods are out of order' }] };
  c.orderNeeds();
  c.snapshot();
  c.actionDone();
  c.status.childNodes = [{ nodeName: '#text', textContent: 'analysis finished' }];
  c.settleDone({ items: [] });
  assert.deepEqual(plain(c.N.done.map((d) => [d.id, d.text, d.undo])), [['b', 'sorted, 2 moved', true]]);
  assert.equal(c.N.before, null);
  assert.equal(c.N.ready, false);
});

test('a sort that makes the last run stale leaves no done lines on its cards', () => {
  // VM round 2026-11-05: Sort put "sorted, …" with undo on all 13 last-run cards.
  const c = layoutContext();
  c.N.data = { items: [{ id: 'b', kind: 'order.violated', group: 0, section: 0, title: '7 mods are out of order' },
    { id: 'log1', group: 3, section: 4, title: 'Furniture — 12 errors' }, { id: 'log2', group: 3, section: 4, title: 'Other — 1 error' }] };
  c.orderNeeds();
  c.snapshot();
  c.actionDone();
  c.settleDone({ items: [] });
  assert.deepEqual(plain(c.N.done.map((d) => d.id)), ['b']);
});

import test from 'node:test';
import assert from 'node:assert/strict';
import { failedCount, waitFor } from './lanzou-upload.mjs';

const failed = '\u4e0a\u4f20\u5931\u8d25 100% \u5931\u8d251\u4e2a'; // "upload failed 100% failed 1"
const again = '\u4e0a\u4f20\u5931\u8d25 37%'; // the row's old text stays while the file is sent again

// Each entry is one round: what the page says and whether the file is in the folder.
function run(rounds, opts = {}) {
  let i = 0, retried = 0;
  const at = () => rounds[Math.min(i, rounds.length - 1)];
  return waitFor({
    uploaded: async () => at().file || null,
    text: async () => at().text || '',
    retry: async () => { retried++; return opts.button !== false; },
    sleep: async () => { i++; },
    expired: () => i >= rounds.length - 1,
    ...opts,
  }).then(r => ({ ...r, retried }));
}

test('only the count of failed files means a failure', () => {
  assert.equal(failedCount(failed), 1);
  assert.equal(failedCount(again), 0);
  assert.equal(failedCount('\u5931\u8d25 0 \u4e2a'), 0);
  assert.equal(failedCount(null), 0);
});

test('a failed upload is retried and then found', async () => {
  const r = await run([{ text: '50%' }, { text: failed }, { text: again }, { file: { id: 7 } }]);
  assert.deepEqual(r, { state: 'uploaded', file: { id: 7 }, tried: 1, retried: 1 });
});

test('an upload that keeps failing ends as failed, not as still uploading', async () => {
  const r = await run(Array(9).fill({ text: failed }));
  assert.equal(r.state, 'failed');
  assert.equal(r.retried, 3);
  assert.equal((await run([{ text: failed }], { button: false })).state, 'failed');
});

test('a slow upload is still waiting when the time is over', async () => {
  assert.equal((await run([{ text: '10%' }, { text: '20%' }])).state, 'waiting');
});

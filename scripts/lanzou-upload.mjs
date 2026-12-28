// What publish-lanzou.mjs reads from the console's upload box, apart from the browser so
// that it can be tested. Labels are escaped so source files stay free of CJK text.

// The box's summary line counts failed files ("failed 1"). A row's own "upload failed" text
// stays on the page while the file is sent again, so only the count is read.
const FAILED = /\u5931\u8d25\s*([1-9]\d*)\s*\u4e2a/;

export function failedCount(pageText) {
  return Number(FAILED.exec(pageText || "")?.[1] || 0);
}

// waitFor polls until the file is in the folder, the time is over, or it failed more than
// `retries` times. Each failure presses the row's retry button.
//   uploaded() -> the file's row or null, text() -> the page's text,
//   retry() -> false when there is no retry button, sleep() waits one round, expired().
export async function waitFor({ uploaded, text, retry, sleep, expired, retries = 3, log = () => {} }) {
  for (let tried = 0; ;) {
    const file = await uploaded();
    if (file) return { state: "uploaded", file, tried };
    if (failedCount(await text())) {
      if (tried >= retries || !(await retry())) return { state: "failed", tried };
      tried++;
      log(`the upload failed on Lanzou's side; retry ${tried} of ${retries}`);
    }
    if (expired()) return { state: "waiting", tried };
    await sleep();
  }
}

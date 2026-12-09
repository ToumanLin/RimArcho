// oneAtATime(read): read, one at a time (18 §2 "Common operations"). A call while a read is
// on its way waits for it and shares the one read after it, which starts once that one has
// answered, so it sees every change made before the call. The window's workspace read: an
// edit's read, the save's after it and a focus check made three reads of the whole list, each
// overtaking the one before, which Go still finished.
export function oneAtATime(read) {
  let now = null, next = null;
  return function again() {
    if (!now) {
      const p = read();
      now = p;
      const clear = () => { if (now === p) now = null; };
      p.then(clear, clear);
      return p;
    }
    if (!next) {
      const after = () => { next = null; return again(); };
      next = now.then(after, after);
    }
    return next;
  };
}

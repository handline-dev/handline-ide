// What turned one text into another, as CodeMirror changes: line by line, each changed run its own change, so a change that arrives
// from elsewhere can be laid over local edits and keep them (one change over the whole span would swallow what was typed inside it).
import { ChangeSet, type ChangeSpec } from '@codemirror/state';
import { matchSeq } from '@handline/app-core/tasks';

export function diffChanges(a: string, b: string): ChangeSet {
  const x = a.split('\n');
  const y = b.split('\n');
  // Offsets of each line's start in a.
  const start: number[] = [];
  let at = 0;
  for (const l of x) {
    start.push(at);
    at += l.length + 1;
  }
  const off = (i: number) => (i < x.length ? start[i] : a.length);
  const changes: ChangeSpec[] = [];
  const replace = ({ i0, i1, j0, j1 }: { i0: number; i1: number; j0: number; j1: number }) => {
    // Lines i0..i1 of a become lines j0..j1 of b.
    const ins = y.slice(j0, j1);
    if (i0 === i1 && !ins.length) return;
    if (i0 === i1) {
      // Pure insert before line i0.
      if (i0 < x.length) changes.push({ from: off(i0), insert: ins.join('\n') + '\n' });
      else changes.push({ from: a.length, insert: '\n' + ins.join('\n') });
      return;
    }
    if (!ins.length) {
      // Pure delete of whole lines, with the line break that ends them (or begins them at the end of the text).
      const from = i1 < x.length ? off(i0) : Math.max(0, off(i0) - 1);
      const to = i1 < x.length ? off(i1) : a.length;
      changes.push({ from, to });
      return;
    }
    const to = i1 < x.length ? off(i1) - 1 : a.length;
    changes.push({ from: off(i0), to, insert: ins.join('\n') });
  };
  // The runs between the kept lines are the changes.
  let i = 0;
  let j = 0;
  for (const [mi, mj] of matchSeq(x, y)) {
    replace({ i0: i, i1: mi, j0: j, j1: mj });
    i = mi + 1;
    j = mj + 1;
  }
  replace({ i0: i, i1: x.length, j0: j, j1: y.length });
  return ChangeSet.of(changes, a.length);
}

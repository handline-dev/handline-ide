// Which items of one sequence are kept in another (lines of a text, words of a line): their longest common subsequence, with the items
// alike at both ends left out of the comparison and a middle too large to compare exactly taken as one change. Pure.

/** The largest middle (items × items) compared exactly; beyond it the middle is one change. */
export const MAX_CELLS = 4_000_000;

/** The pairs [i, j], in order, of an item x[i] kept as y[j]. */
export function matchSeq(x: readonly string[], y: readonly string[], cap = MAX_CELLS): [number, number][] {
  let pre = 0;
  while (pre < x.length && pre < y.length && x[pre] === y[pre]) pre++;
  let suf = 0;
  while (suf < x.length - pre && suf < y.length - pre && x[x.length - 1 - suf] === y[y.length - 1 - suf]) suf++;
  const out: [number, number][] = [];
  for (let k = 0; k < pre; k++) out.push([k, k]);
  const n = x.length - pre - suf;
  const m = y.length - pre - suf;
  if (n > 0 && m > 0 && n * m <= cap) {
    const w = m + 1;
    const L = new Uint32Array((n + 1) * w);
    for (let i = n - 1; i >= 0; i--)
      for (let j = m - 1; j >= 0; j--)
        L[i * w + j] = x[pre + i] === y[pre + j] ? L[(i + 1) * w + j + 1] + 1 : Math.max(L[(i + 1) * w + j], L[i * w + j + 1]);
    let i = 0;
    let j = 0;
    while (i < n && j < m) {
      if (x[pre + i] === y[pre + j]) out.push([pre + i++, pre + j++]);
      else if (L[(i + 1) * w + j] >= L[i * w + j + 1]) i++;
      else j++;
    }
  }
  for (let k = suf; k > 0; k--) out.push([x.length - k, y.length - k]);
  return out;
}

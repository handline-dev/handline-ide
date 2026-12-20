// Closed web tabs whose slot is still drawn, in a window fading out: each page goes with its last slot, not before (webPages.tsx).

const leaving = new Set<string>();

export const webLeaving = {
  add: (tab: string) => void leaving.add(tab),
  has: (tab: string) => leaving.has(tab),
  /** The tab is laid out again: its page stays. True when it was leaving. */
  back: (tab: string) => leaving.delete(tab),
  /** The tabs no longer drawn anywhere, taken out to go. */
  done(drawn: (tab: string) => boolean) {
    const out = [...leaving].filter((tab) => !drawn(tab));
    for (const tab of out) leaving.delete(tab);
    return out;
  },
};

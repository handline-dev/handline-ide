// The device tokens an older app's page kept in its own storage, a file on disk any agent session can read.

/** Empties every token the page kept, its addresses' and its clusters'; the rest of a cluster's record stays. A page that kept one also
 * kept what it read, the accounts' emails in it: that goes too. */
export function dropTokens(store: Pick<Storage, 'length' | 'key' | 'getItem' | 'setItem' | 'removeItem'>): void {
  const keys = Array.from({ length: store.length }, (_, i) => store.key(i) ?? '');
  const older = keys.some((k) => k.startsWith('token:'));
  for (const k of keys) {
    if (k.startsWith('token:') || (older && k.startsWith('kept:cache:'))) store.removeItem(k);
    else if (k.startsWith('cluster:')) store.setItem(k, tokenless(store.getItem(k) ?? ''));
  }
}

function tokenless(record: string): string {
  try {
    const r: unknown = JSON.parse(record);
    return r && typeof r === 'object' ? JSON.stringify({ ...r, token: '' }) : '';
  } catch {
    return '';
  }
}

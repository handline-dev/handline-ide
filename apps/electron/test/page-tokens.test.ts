import { test } from 'node:test';
import assert from 'node:assert/strict';
import { dropTokens } from '#src/page-tokens.ts';

test("the page's kept tokens go, its addresses' and its clusters', and the rest of its storage stays", () => {
  const m = new Map([
    ['token:ws://a/rpc', 'tok'],
    ['token:ws://b/rpc', 'tok'],
    ['cluster:n1', JSON.stringify({ token: 'tok', device: 'd1', doors: ['ws://a/rpc'] })],
    ['cluster:n2', 'not json tok'],
    ['cluster-of:ws://a/rpc', 'n1'],
    ['kept:cache:ws://a/rpc', 'a@example.com'],
    ['web:tabs', '[]'],
  ]);
  dropTokens({
    get length() {
      return m.size;
    },
    key: (i) => [...m.keys()][i] ?? null,
    getItem: (k) => m.get(k) ?? null,
    setItem: (k, v) => void m.set(k, v),
    removeItem: (k) => void m.delete(k),
  });
  assert.deepEqual(Object.fromEntries(m), {
    'cluster:n1': JSON.stringify({ token: '', device: 'd1', doors: ['ws://a/rpc'] }),
    'cluster:n2': '',
    'cluster-of:ws://a/rpc': 'n1',
    'web:tabs': '[]',
  });
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Cookie, CookiesSetDetails } from 'electron';
import { KEEP_S, keepSessionCookies, type CookieStore } from '#src/web-cookies.ts';

const cookie = (c: Partial<Cookie>): Cookie => ({ name: 'sid', value: 'v', sameSite: 'lax', path: '/', ...c });

/** A store whose lookup finds `live`, as the network service holds it when the keep looks. */
function store(live: Cookie[] = []) {
  const set: CookiesSetDetails[] = [];
  let changed: Parameters<CookieStore['on']>[1] = () => undefined;
  const s: CookieStore = {
    on: (_e, l) => (changed = l),
    get: async ({ name }) => live.filter((c) => c.name === name),
    set: async (d) => void set.push(d),
  };
  keepSessionCookies(s, () => 1000);
  const change = async (c: Cookie, { removed = false } = {}) => {
    changed({}, c, 'explicit', removed);
    await new Promise((ok) => setImmediate(ok));
  };
  return { set, change };
}

test('a session cookie is set again with an expiry, host-only staying host-only and its flags kept', async () => {
  const host = cookie({ domain: 'idmsa.example.com', hostOnly: true, path: '/auth', secure: true, httpOnly: true, session: true });
  const wide = cookie({
    name: 'w',
    domain: '.example.com',
    hostOnly: false,
    secure: false,
    httpOnly: false,
    sameSite: 'strict',
    session: true,
  });
  const { set, change } = store([host, wide]);
  await change(host);
  await change(wide);
  assert.deepEqual(set, [
    {
      url: 'https://idmsa.example.com/auth',
      name: 'sid',
      value: 'v',
      path: '/auth',
      secure: true,
      httpOnly: true,
      sameSite: 'lax',
      expirationDate: 1000 + KEEP_S,
    },
    {
      url: 'http://example.com/',
      name: 'w',
      value: 'v',
      domain: '.example.com',
      path: '/',
      secure: false,
      httpOnly: false,
      sameSite: 'strict',
      expirationDate: 1000 + KEEP_S,
    },
  ]);
});

test('a cookie with an expiry, one removed, one gone or replaced before the keep looks, and a partitioned one are left as they are', async () => {
  const c = cookie({ domain: 'example.com', hostOnly: true, session: true });
  const { set, change } = store([cookie({ domain: 'example.com', hostOnly: true, session: true, value: 'newer' })]);
  await change(cookie({ domain: 'example.com', session: false, expirationDate: 5000 }));
  await change(c, { removed: true });
  await change(c);
  await change(cookie({ name: 'chips', domain: 'example.com', session: true }));
  assert.deepEqual(set, []);
});

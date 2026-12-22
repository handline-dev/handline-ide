import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { browserSignIn, browserSignInCancel, BrowserSignInCancelled } from '#src/browser-signin.ts';
import { inviteId, inviteOf, ownServer, signedInAs } from '#src/invite.ts';

/** Opens the browser as the account server would send it back: to redirect_uri with `back`'s query and the state; `page` gets where
 * the listener then sends the browser on to. */
const comeBack = (back: Record<string, string>, page?: (to: Promise<string | null>) => void) => async (url: string) => {
  const u = new URL(url);
  const q = new URLSearchParams({ ...back, state: u.searchParams.get('state')! });
  const wrong = await fetch(`${u.searchParams.get('redirect_uri')}?${new URLSearchParams({ code: 'x', state: 'other' })}`);
  assert.equal(wrong.status, 404, 'a wrong state is not taken');
  const res = fetch(`${u.searchParams.get('redirect_uri')}?${q}`, { redirect: 'manual' });
  page?.(res.then((r) => (r.status === 302 ? r.headers.get('location') : null)));
  if (!page) await res;
};

test('the browser comes back to the loopback listener with the code; its address and the provider page are as the server reads them', async () => {
  let opened = '';
  let to: Promise<string | null> = Promise.resolve(null);
  const got = await browserSignIn({
    server: 'https://accounts.test/',
    provider: 'github',
    open: (url) => {
      opened = url;
      return comeBack({ code: 'c0de' }, (p) => {
        to = p;
      })(url);
    },
  });
  assert.equal(got.code, 'c0de');
  browserSignInCancel();
  got.finish(true);
  assert.equal(await to, 'https://accounts.test/v1/signin/done', 'the browser waits for the redeem, then sees the Signed in page');
  const u = new URL(opened);
  assert.match(got.verifier, /^[A-Za-z0-9_-]{43}$/);
  assert.equal(u.searchParams.get('code_challenge'), createHash('sha256').update(got.verifier).digest('base64url'));
  assert.equal(u.searchParams.get('code_challenge_method'), 'S256');
  assert.equal(`${u.origin}${u.pathname}`, 'https://accounts.test/v1/signin/github');
  assert.match(u.searchParams.get('redirect_uri')!, /^http:\/\/127\.0\.0\.1:\d+\/[0-9a-f]{32}$/);
  assert.ok(u.searchParams.get('state')!.length <= 128);
});

test('cancel closes the pending listener and frees the next sign-in', async () => {
  const options = { server: 'https://a.test', provider: 'google' as const };
  let pending!: Promise<unknown>;
  const opened = await new Promise<string>((open) => {
    pending = browserSignIn({ ...options, open });
  });
  const back = new URL(opened).searchParams.get('redirect_uri')!;
  await assert.rejects(browserSignIn({ ...options, open: () => undefined }), /already waiting/);
  const cancelled = assert.rejects(pending, BrowserSignInCancelled);
  browserSignInCancel();
  await cancelled;
  await assert.rejects(fetch(back));

  let openedAgain = false;
  const next = browserSignIn({ ...options, open: () => void (openedAgain = true) });
  browserSignInCancel();
  await assert.rejects(next, BrowserSignInCancelled);
  assert.equal(openedAgain, false);
});

test('the app sign-in leaves the provider choice to the browser and names this Mac', async () => {
  let to: Promise<string | null> = Promise.resolve(null);
  const got = await browserSignIn({
    server: 'https://accounts.test',
    device: 'Studio Mac',
    open: (url) => {
      const opened = new URL(url);
      assert.equal(opened.pathname, '/v1/signin');
      assert.equal(opened.searchParams.get('device'), 'Studio Mac');
      return comeBack({ code: 'c0de' }, (page) => {
        to = page;
      })(url);
    },
  });
  got.finish(false);
  assert.equal(await to, 'https://accounts.test/v1/signin/failed');
});

test('a sign-in not finished, not redeemed, or not come back in time, is refused and its browser shown the error page', async () => {
  let to: Promise<string | null> = Promise.resolve(null);
  await assert.rejects(
    browserSignIn({
      server: 'https://a.test',
      provider: 'google',
      open: comeBack({ error: 'access_denied' }, (p) => {
        to = p;
      }),
    }),
    /Not signed in/,
  );
  assert.equal(await to, 'https://a.test/v1/signin/failed');
  const refused = await browserSignIn({
    server: 'https://a.test',
    provider: 'google',
    open: comeBack({ code: 'c' }, (p) => {
      to = p;
    }),
  });
  refused.finish(false);
  assert.equal(await to, 'https://a.test/v1/signin/failed');
  const unheard = await browserSignIn({
    server: 'https://a.test',
    provider: 'google',
    finishMs: 20,
    open: comeBack({ code: 'c' }, (p) => {
      to = p;
    }),
  });
  assert.equal(await to, 'https://a.test/v1/signin/failed', 'a redeem that never says is shown as failed');
  unheard.finish(true);
  await assert.rejects(browserSignIn({ server: 'https://a.test', provider: 'google', open: () => undefined, waitMs: 20 }), /timed out/);
});

test('a reload of the waiting tab gets the answer, and a tab closed while waiting still closes the listener', async () => {
  let back = '';
  const got = await browserSignIn({
    server: 'https://a.test',
    provider: 'github',
    open: (url) => {
      const u = new URL(url);
      back = `${u.searchParams.get('redirect_uri')}?${new URLSearchParams({ code: 'c', state: u.searchParams.get('state')! })}`;
      const gone = new AbortController();
      void fetch(back, { signal: gone.signal }).catch(() => undefined);
      setTimeout(() => gone.abort(), 20);
    },
  });
  await new Promise((r) => setTimeout(r, 40));
  const reload = fetch(back, { redirect: 'manual' });
  await new Promise((r) => setTimeout(r, 20));
  got.finish(true);
  assert.equal((await reload).headers.get('location'), 'https://a.test/v1/signin/done');
  await assert.rejects(fetch(back), 'the listener is closed');
});

test('an invite link reads its ticket and account server; anything else is no invite', () => {
  assert.deepEqual(inviteOf('https://handline.dev/join/tk1#from=Sam&cluster=Lake'), { ticket: 'tk1', server: 'https://api.handline.dev' });
  assert.deepEqual(inviteOf(' https://handline.dev/join/tk1#as=http%3A%2F%2F127.0.0.1%3A9 '), {
    ticket: 'tk1',
    server: 'http://127.0.0.1:9',
  });
  assert.equal(inviteOf('handline://pair?host=a&code=b'), null);
  assert.equal(inviteOf('https://mac.local/#pair=c0de'), null);
  assert.equal(inviteOf('https://handline.dev/join/tk1#as=javascript%3Aalert(1)'), null);
  assert.equal(inviteOf('https://handline.dev/join/tk1#as=http%3A%2F%2Fevil.example'), null);
  assert.match(inviteId({ ticket: 'tk1', server: '' }), /^[0-9a-f]{8}$/);
  assert.equal(signedInAs('signed in as mina.k@example.com\n'), 'mina.k@example.com');
  assert.equal(signedInAs('something else\n'), '');
});

test("the own master signs in at $HANDLINE_ACCOUNT_SERVER when it is safe to send a browser to, else at Handline's own", () => {
  assert.equal(ownServer(undefined), 'https://api.handline.dev');
  assert.equal(ownServer('https://staging.example'), 'https://staging.example');
  assert.equal(ownServer('http://127.0.0.1:9'), 'http://127.0.0.1:9');
  assert.equal(ownServer('http://evil.example'), 'https://api.handline.dev');
});

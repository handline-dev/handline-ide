import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { browserSignIn } from '#src/browser-signin.ts';
import { inviteId, inviteOf, ownServer, signedInAs } from '#src/invite.ts';

/** Opens the browser as the account server would send it back: to redirect_uri with `back`'s query and the state (or `state`). */
const comeBack = (back: Record<string, string>, state?: string) => async (url: string) => {
  const u = new URL(url);
  const q = new URLSearchParams({ ...back, state: state ?? u.searchParams.get('state')! });
  const wrong = await fetch(`${u.searchParams.get('redirect_uri')}?${new URLSearchParams({ code: 'x', state: 'other' })}`);
  assert.equal(wrong.status, 404, 'a wrong state is not taken');
  await fetch(`${u.searchParams.get('redirect_uri')}?${q}`);
};

test('the browser comes back to the loopback listener with the code; its address and the provider page are as the server reads them', async () => {
  let opened = '';
  const got = await browserSignIn({
    server: 'https://accounts.test/',
    provider: 'github',
    open: (url) => {
      opened = url;
      return comeBack({ code: 'c0de' })(url);
    },
  });
  assert.equal(got.code, 'c0de');
  const u = new URL(opened);
  assert.match(got.verifier, /^[A-Za-z0-9_-]{43}$/);
  assert.equal(u.searchParams.get('code_challenge'), createHash('sha256').update(got.verifier).digest('base64url'));
  assert.equal(u.searchParams.get('code_challenge_method'), 'S256');
  assert.equal(`${u.origin}${u.pathname}`, 'https://accounts.test/v1/signin/github');
  assert.match(u.searchParams.get('redirect_uri')!, /^http:\/\/127\.0\.0\.1:\d+\/[0-9a-f]{32}$/);
  assert.ok(u.searchParams.get('state')!.length <= 128);
});

test('a sign-in not finished, or not come back in time, is refused', async () => {
  await assert.rejects(
    browserSignIn({ server: 'https://a.test', provider: 'google', open: comeBack({ error: 'access_denied' }) }),
    /Not signed in/,
  );
  await assert.rejects(browserSignIn({ server: 'https://a.test', provider: 'google', open: () => undefined, waitMs: 20 }), /timed out/);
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

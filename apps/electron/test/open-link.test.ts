import assert from 'node:assert/strict';
import test from 'node:test';
import { OpenLinks, isPairLink, joinLinkOf } from '#src/open-link.ts';

test('a pairing link on a Tailscale name the app is opened with waits for the window, then each goes straight to it; handline://open only brings the app to the front; anything else is dropped', () => {
  const links = new OpenLinks(() => assert.fail('Unexpected browser link'));
  const routes: unknown[] = [];
  const pairing = 'handline://pair?host=a.ts.net%3A7443&code=X';
  let fronts = 0;
  links.add(pairing);
  links.add('handline://other');
  links.add('https://a.ts.net:7443/#pair=X');
  links.add(`handline://pair?host=studio.evil.example%3A443&code=X&fp=${'ab'.repeat(32)}`); // any web page can open one
  links.add('handline://pair?code=X');
  links.serve((route) => (route ? routes.push(route) : fronts++));
  assert.deepEqual(routes, [{ screen: 'join', id: pairing, event: 'open-url' }]);
  assert.equal(fronts, 0);
  links.add('handline://open');
  assert.equal(fronts, 1);
  links.add('handline://');
  assert.equal(fronts, 2);
  const nextPairing = 'handline://pair?host=b.ts.net%3A7443&code=Y';
  links.add(nextPairing);
  assert.deepEqual(routes.at(-1), { screen: 'join', id: nextPairing, event: 'open-url' });
  assert.equal(isPairLink(`handline://pair?code=${'x'.repeat(2048)}`), false);
});

test('a legacy invite link opens the HTTPS invite page in the browser', () => {
  const browserLinks: string[] = [];
  const links = new OpenLinks((url) => browserLinks.push(url));
  links.add('handline://join/tk1#from=Ann&cluster=Blue');
  links.serve(() => assert.fail('Unexpected app navigation'));
  links.add('handline://join/tk2');
  links.add('handline://join/a/b');
  links.add('handline://join/');
  links.add(`handline://join/${'x'.repeat(2048)}`);
  assert.deepEqual(browserLinks, ['https://handline.dev/join/tk1#from=Ann&cluster=Blue', 'https://handline.dev/join/tk2']);
  assert.equal(joinLinkOf('handline://join/tk?x=1'), null);
  assert.equal(joinLinkOf('handline://join/%2e%2e'), null);
});

test('a team link waits for the window and forwards only the cluster id and display name', () => {
  const links = new OpenLinks(() => assert.fail('Unexpected browser link'));
  const id = 'ff8b6bfd-222e-4eb6-8312-4b52dc98e710';
  const routes: unknown[] = [];
  links.add(`handline://team/${id}#name=Blue%20Bay&as=https://other.example`);
  links.add(`handline://team/${id}?name=Blue`);
  links.add('handline://team/..#name=Blue');
  links.add(`handline://team/${id}#name=${'x'.repeat(2048)}`);
  links.serve((route) => routes.push(route));
  assert.deepEqual(routes, [{ screen: 'account-team', id: `handline://team/${id}#name=Blue+Bay`, event: 'open-url' }]);
});

test('a team link keeps its sign-in code in the app and sends the page the team and its name only', async () => {
  const { peekHandoff } = await import('#src/handoff-codes.ts');
  const team = '54d1776b-335d-426a-a9f5-55aecc0b1ed6';
  const code = 'a-one-time-code-of-enough-length';
  const links = new OpenLinks(() => undefined);
  const routes: unknown[] = [];
  links.serve((route) => routes.push(route));
  links.add(`handline://team/${team}#name=Solar%20Meadow&code=${code}`);
  assert.deepEqual(routes, [{ screen: 'account-team', id: `handline://team/${team}#name=Solar+Meadow`, event: 'open-url' }]);
  assert.equal(JSON.stringify(routes).includes(code), false);
  assert.equal(peekHandoff(team), code);
  links.add(`handline://team/${team}#name=X&code=short`); // not a code: ignored, the old one stays
  assert.equal(peekHandoff(team), code);
});

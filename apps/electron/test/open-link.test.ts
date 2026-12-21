import assert from 'node:assert/strict';
import test from 'node:test';
import { OpenLinks, isPairLink, joinLinkOf } from '#src/open-link.ts';

test('a pairing link on a Tailscale name the app is opened with waits for the window, then each goes straight to it; handline://open only brings the app to the front; anything else is dropped', () => {
  const l = new OpenLinks();
  const got: string[] = [];
  let fronts = 0;
  l.add('handline://pair?host=a.ts.net%3A7443&code=X');
  l.add('handline://other');
  l.add('https://a.ts.net:7443/#pair=X');
  l.add(`handline://pair?host=studio.evil.example%3A443&code=X&fp=${'ab'.repeat(32)}`); // any web page can open one
  l.add('handline://pair?code=X');
  l.serve((u) => (u ? got.push(u) : fronts++));
  assert.deepEqual(got, ['handline://pair?host=a.ts.net%3A7443&code=X']);
  assert.equal(fronts, 0);
  l.add('handline://open');
  assert.equal(fronts, 1);
  l.add('handline://pair?host=b.ts.net%3A7443&code=Y');
  assert.deepEqual(got.at(-1), 'handline://pair?host=b.ts.net%3A7443&code=Y');
  assert.equal(isPairLink(`handline://pair?code=${'x'.repeat(2048)}`), false);
});

test('a legacy invite link becomes an HTTPS invite link on the Handline site', () => {
  const l = new OpenLinks();
  const got: string[] = [];
  l.serve((u) => u && got.push(u));
  l.add('handline://join/tk1#from=Ann&cluster=Blue');
  l.add('handline://join/tk2');
  l.add('handline://join/a/b');
  l.add('handline://join/');
  l.add(`handline://join/${'x'.repeat(2048)}`);
  assert.deepEqual(got, ['https://handline.dev/join/tk1#from=Ann&cluster=Blue', 'https://handline.dev/join/tk2']);
  assert.equal(joinLinkOf('handline://join/tk?x=1'), null);
  assert.equal(joinLinkOf('handline://join/%2e%2e'), null);
});

test('a team link waits for the window and forwards only the cluster id and display name', () => {
  const links = new OpenLinks();
  const id = 'ff8b6bfd-222e-4eb6-8312-4b52dc98e710';
  const got: (string | null)[] = [];
  links.add(`handline://team/${id}#name=Blue%20Bay&as=https://other.example`);
  links.add(`handline://team/${id}?name=Blue`);
  links.add('handline://team/..#name=Blue');
  links.add(`handline://team/${id}#name=${'x'.repeat(2048)}`);
  links.serve((link) => got.push(link));
  assert.deepEqual(got, [`handline://team/${id}#name=Blue+Bay`]);
});

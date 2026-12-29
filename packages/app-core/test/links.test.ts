import assert from 'node:assert/strict';
import { test } from 'node:test';
import { buildJoinLink, buildPairLink, pairingOffer, parseJoinLink, parsePairHash, parsePairLink } from '@handline/client';

const fp = 'ab'.repeat(32);

test('a built pairing link parses back', () => {
  const p = { host: 'mac.tail1.ts.net:7443', code: 'AB-12 x', fp, relay: { nk: 'n', tk: 't', as: 'https://s.example' } };
  assert.deepEqual(parsePairLink(buildPairLink(p)), p);
  assert.deepEqual(parsePairLink(buildPairLink({ host: 'h:1', code: 'c', fp: null })), { host: 'h:1', code: 'c', fp: null });
});

test('the fingerprint of the door’s signing key (sg) rides through a pairing link', () => {
  const p = { host: 'mac.ts.net:7443', code: 'AB', fp, signer: 'cd'.repeat(32) };
  assert.deepEqual(parsePairLink(buildPairLink(p)), p);
  assert.deepEqual(parsePairLink(`https://mac.ts.net:7443/#pair=AB&fp=${fp}&sg=${p.signer}`), p);
  assert.equal(parsePairLink(`https://mac.ts.net:7443/#pair=AB&fp=${fp}&sg=zz`)?.signer, undefined);
});

test('a web pairing link is read with its code anywhere in the hash', () => {
  assert.deepEqual(parsePairLink(`https://mac.ts.net:7443/#pair=AB&fp=${fp}`), { host: 'mac.ts.net:7443', code: 'AB', fp });
  assert.deepEqual(parsePairLink(' http://192.168.0.5:7443/#fp=00&pair=AB '), { host: '192.168.0.5:7443', code: 'AB', fp: '00' });
});

test('anything else is not a pairing link', () => {
  for (const t of [
    'https://example.com/',
    'handline://pair?code=1',
    'handline://pair?host=h',
    'handline://open?x=1',
    'a word',
    '',
    'ftp://h/#pair=1',
  ]) {
    assert.equal(parsePairLink(t), null, t);
  }
});

test('the hash of a web link', () => {
  assert.deepEqual(parsePairHash(`#pair=a%20b&fp=${fp}`), { code: 'a b', fp });
  assert.equal(parsePairHash('#other=1'), null);
});

test('a join link is read in both forms and built as the https one', () => {
  const j = { ticket: 'aB3_-x', hash: '#from=Sam&as=https%3A%2F%2Fs.example' };
  assert.deepEqual(parseJoinLink(`handline://join/${j.ticket}${j.hash}`), j);
  assert.deepEqual(parseJoinLink(` https://handline.dev/join/${j.ticket}${j.hash} `), j);
  assert.deepEqual(parseJoinLink(buildJoinLink(j)), j);
  assert.deepEqual(parseJoinLink('handline://join/tk1'), { ticket: 'tk1', hash: '' });
  for (const t of ['https://handline.dev/join/', 'https://handline.dev/join/a/b', 'handline://join/a.b', 'handline://pair?code=1']) {
    assert.equal(parseJoinLink(t), null, t);
  }
});

test('a pairing link is trusted by its fingerprint, or by a Tailscale name', () => {
  assert.deepEqual(pairingOffer({ host: '10.0.0.2:7788', code: 'c', fp: 'AB12' }), {
    host: '10.0.0.2:7788',
    fingerprint: 'ab12',
    code: 'c',
  });
  assert.deepEqual(pairingOffer({ host: 'BOX.tail1.TS.NET.:7788', code: 'c', fp: null }), {
    host: 'BOX.tail1.TS.NET.:7788',
    fingerprint: null,
    code: 'c',
  });
  assert.throws(() => pairingOffer({ host: '192.168.1.5:7788', code: 'c', fp: null }), /not a Tailscale name/);
});

test('a link’s other addresses survive reading and rebuilding it', () => {
  const p = { host: 'mac.ts.net:7443', more: ['192.168.0.5:7443', 'studio.local:7443'], code: 'AB', fp };
  assert.deepEqual(parsePairLink(buildPairLink(p)), p);
  const web = `https://mac.ts.net:7443/#pair=AB&fp=${fp}&a=192.168.0.5%3A7443&a=studio.local%3A7443`;
  assert.deepEqual(parsePairLink(web), p);
});

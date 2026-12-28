import assert from 'node:assert/strict';
import { test } from 'node:test';
import { codeFrom, invite } from '#src/invite.ts';

const FP = 'ab'.repeat(32);

test('an invite link carries the code, and the fingerprint of a self-made certificate', () => {
  assert.deepEqual(invite('#pair=5S3K-R92R'), { code: '5S3K-R92R', fp: null, signer: null });
  assert.deepEqual(invite(`#pair=5S3K%2DR92R&fp=${FP.toUpperCase()}`), { code: '5S3K-R92R', fp: FP, signer: null });
  assert.deepEqual(invite(`#pair=5S3K&fp=${FP}&sg=${FP.toUpperCase()}`), { code: '5S3K', fp: FP, signer: FP });
  assert.equal(invite('#settings'), null);
  assert.equal(invite('#pair=%E0%A4%A'), null);
});

test('pasted whole, a bare code or an old handline:// line gives the code', () => {
  assert.equal(codeFrom(` https://home.tail1.ts.net:7443/#pair=5S3K&fp=${FP} `), '5S3K');
  assert.equal(codeFrom('handline://pair?host=h&code=7Q2X'), '7Q2X');
  assert.equal(codeFrom(' 7Q2X '), '7Q2X');
});

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { deviceCall } from '#src/devicecalls.ts';

const host = { devices: [{ id: 'd-phone', push: false }], accepted: (message: string) => ({ accepted: true, message }) };
const call = (extra: Record<string, unknown>) =>
  deviceCall(host as never, 'device.push_token', { device: 'd-phone', platform: 'apns', token: 't', ...extra });
const key = (bytes: number) => Buffer.alloc(bytes, 7).toString('base64url');

test('a push registration takes no seal key or an X-Wing sized one, and refuses any other', () => {
  assert.doesNotThrow(() => call({}));
  assert.doesNotThrow(() => call({ seal_pub: '' }));
  assert.doesNotThrow(() => call({ seal_pub: key(1216) }));
  for (const bad of ['AAAA', key(1215), key(1217), `${key(1216)}=`, 5]) assert.throws(() => call({ seal_pub: bad }), /seal_pub/);
});

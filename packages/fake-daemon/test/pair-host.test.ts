import { test } from 'node:test';
import assert from 'node:assert/strict';
import { type RpcError } from '@handline/client';
import { setup } from '#src/helpers.ts';

test('device.pair names the address it is given, with that door scheme and fingerprint; one not listed is refused', async () => {
  const { client } = setup();
  await client.start();
  const pick = await client.call('device.pair', { request_id: 'p1' });
  assert.match(pick.web_link, /^https:\/\/mac\.tail1\.ts\.net:7443\/#pair=/);
  const wifi = await client.call('device.pair', { host: '192.168.1.20', request_id: 'p2' });
  assert.match(wifi.web_link, new RegExp(`^https://192\\.168\\.1\\.20:7443/#pair=${wifi.code}&fp=${wifi.fingerprint}$`));
  assert.ok(wifi.fingerprint);
  const local = await client.call('device.pair', { host: 'mac.local', request_id: 'p3' }); // not listening yet: the pair opens its door
  assert.match(local.web_link, /^https:\/\/mac\.local:7443\//);
  await assert.rejects(client.call('device.pair', { host: '10.9.9.9', request_id: 'p4' }), (e: RpcError) => e.data?.gate === 'network');
});

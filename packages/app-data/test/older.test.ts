import { describe, expect, it } from 'vitest';
import { RpcError, type HelloResult } from '@handline/client';
import { olderCall } from '#src/older.ts';

const hello = (daemon: string) => ({ daemon, methods: [{ name: 'setting.set', allowed: true }] }) as unknown as HelloResult;
const app = { sha: 'abcdef123456', version: '0.1.544' };
const answer = (data: Record<string, unknown>, method: string) => {
  const e = new RpcError('bad_request', 'refused', data);
  e.method = method;
  return e;
};
const missing = answer({ field: 'method' }, 'device.update');
const unknownKey = answer({ field: 'key', unknown: 'setting' }, 'setting.set');
const badValue = answer({ field: 'value' }, 'setting.set');

describe('a call one build lacks', () => {
  it('a method the older daemon does not serve names the daemon', () => {
    expect(olderCall(missing, hello('0.1.538+9586de5c'), app)).toBe('daemon');
  });
  it('a setting key the older daemon does not know names the daemon, also when it says so only by field', () => {
    expect(olderCall(unknownKey, hello('0.1.538+9586de5c'), app)).toBe('daemon');
    expect(olderCall(answer({ field: 'key' }, 'setting.set'), hello('0.1.538+9586de5c'), app)).toBe('daemon');
  });
  it('a newer daemon that dropped the method names the app', () => {
    expect(olderCall(missing, hello('0.1.550+0123456789ab'), app)).toBe('app');
  });
  it("on the same build the daemon's own words show as they are", () => {
    expect(olderCall(unknownKey, hello('0.1.544+abcdef123456'), app)).toBeNull();
    expect(olderCall(badValue, hello('0.1.538+9586de5c'), app)).toBeNull();
  });
});

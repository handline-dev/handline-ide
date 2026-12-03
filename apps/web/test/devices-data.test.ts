import { describe, expect, it } from 'vitest';
import type { Device, Node } from '@handline/client';
import { canUpdate, deviceRows, isStale } from '#src/settings/data/devices.ts';
import { pairingFrom } from '#src/settings/data/pair.ts';

const now = Date.parse('2026-11-06T00:00:00Z');
const day = 86_400_000;
const seen = (days: number) => new Date(now - days * day).toISOString();

describe('isStale', () => {
  it('is a device not connected and not seen for over 30 days', () => {
    expect(isStale({ connected: false, last_seen: seen(31) }, now)).toBe(true);
    expect(isStale({ connected: false, last_seen: seen(30) }, now)).toBe(false);
  });
  it('is never a connected device or one never seen', () => {
    expect(isStale({ connected: true, last_seen: seen(90) }, now)).toBe(false);
    expect(isStale({ connected: false, last_seen: null }, now)).toBe(false);
  });
});

const iso = (minsAgo: number) => new Date(now - minsAgo * 60_000).toISOString();
const dev = (id: string, o: Partial<Device> = {}): Device => ({
  id,
  name: id,
  role: 'owner',
  person: 'p1',
  created: iso(600),
  last_seen: iso(1),
  connected: true,
  push: false,
  ...o,
});
const node = (id: string, o: Partial<Node> = {}): Node => ({
  id,
  person: 'p1',
  name: id,
  joined_at: iso(600),
  last_seen: iso(0),
  master_number: 1,
  master: false,
  self: false,
  online: true,
  lending: 'run',
  ...o,
});
const master = node('n-master', { name: 'ron-mbp', master: true, self: true });
const opts = { me: 'p1', here: null, paused: false, now };

describe('deviceRows', () => {
  it("puts the master's own Mac first, on Run, Pause while the daemon is paused, and marks it here when the app is no paired device", () => {
    const [m] = deviceRows({ devices: [], nodes: [master], agents: [{ key: 'ui', node: 'n-master' }], opts });
    expect(m).toMatchObject({ id: 'n-master', master: true, here: true, mine: true, mode: 'run', state: 'running', agents: ['ui'] });
    expect(deviceRows({ devices: [], nodes: [master], agents: [], opts: { ...opts, paused: true } })[0]).toMatchObject({
      mode: 'pause',
      state: 'paused',
    });
  });

  it("lists the master's own device once, as its node row, and not at all before node.status has it", () => {
    const own = dev('d-own', { kind: 'mac', master: true });
    expect(deviceRows({ devices: [own], nodes: [master], agents: [], opts }).map((r) => r.id)).toEqual(['n-master']);
    expect(deviceRows({ devices: [own], nodes: [], agents: [], opts })).toEqual([]);
  });

  it("joins a Mac's device to its node: its mode, online, agents and what it lacks", () => {
    const studio = dev('d-studio', { kind: 'mac', lending: 'run' });
    const lacks = [{ agent: 'ui', why: 'its project is not there' }];
    const rows = deviceRows({
      devices: [studio],
      nodes: [master, node('n-studio', { device: 'd-studio', lacks })],
      agents: [{ key: 'core', node: 'n-studio' }],
      opts,
    });
    expect(rows[1]).toMatchObject({ id: 'd-studio', runner: true, mode: 'run', state: 'running', agents: ['core'], lacks });
  });

  it('tells offline, off, paused and starting apart, offline first', () => {
    const at = (lending: Device['lending'], n: Partial<Node> | null, o: Partial<Device> = {}) =>
      deviceRows({
        devices: [dev('d', { kind: 'mac', lending, ...o })],
        nodes: n ? [node('n', { device: 'd', ...n })] : [],
        agents: [],
        opts,
      })[0].state;
    expect(at('pause', { lending: 'pause' })).toBe('paused');
    expect(at('off', null)).toBe('off');
    expect(at('off', null, { connected: false })).toBe('offline');
    expect(at('run', { online: false, last_seen: iso(5) })).toBe('offline');
    expect(at('run', { online: false, last_seen: null }, { connected: false })).toBe('starting');
  });

  it('gives a phone or a browser no mode, and lets only its own person set a Mac', () => {
    const rows = deviceRows({
      devices: [dev('phone', { kind: 'ios' }), dev('bob-mac', { kind: 'mac', person: 'p2', lending: 'off' })],
      nodes: [],
      agents: [],
      opts,
    });
    expect(rows.find((r) => r.id === 'phone')).toMatchObject({ runner: false, mode: null, state: 'connected' });
    expect(rows.find((r) => r.id === 'bob-mac')).toMatchObject({ runner: true, mine: false });
  });
});

describe('a Mac on another build', () => {
  const m = { ...master, version: 'new' };
  const row = (n: Partial<Node>, o: { me?: string; buildAuto?: boolean; person?: string } = {}) =>
    deviceRows({
      devices: [dev('d', { kind: 'mac', lending: 'run', person: o.person ?? 'p1' })],
      nodes: [m, node('n', { device: 'd', version: 'old', ...n })],
      agents: [],
      opts: {
        ...opts,
        me: o.me ?? 'p1',
        buildAuto: o.buildAuto,
      },
    }).find((r) => r.id === 'd')!;
  it("is behind while online on a version that is not the master's", () => {
    expect(row({}).behind).toBe(true);
    expect(row({ version: 'new' }).behind).toBe(false);
    expect(row({ online: false }).behind).toBe(false);
    expect(row({ version: undefined }).behind).toBe(false);
  });
  it("takes the master's build by itself under Auto on the owner's machine; else its own person updates it", () => {
    expect(row({})).toMatchObject({ updating: true });
    expect(canUpdate(row({}))).toBe(false);
    expect(canUpdate(row({}, { buildAuto: false }))).toBe(true);
    const bobs = row({ person: 'p2' }, { me: 'p2', person: 'p2' });
    expect(bobs.updating).toBe(false);
    expect(canUpdate(bobs)).toBe(true);
    expect(canUpdate(row({ person: 'p2' }, { person: 'p2' }))).toBe(false);
  });
  it('says an app version ready on a Mac online, which its own person may have installed', () => {
    const ready = { version: 'new', app: { version: '0.1.16', ready: '0.1.17' } };
    expect(row(ready).appReady).toBe('0.1.17');
    expect(canUpdate(row(ready))).toBe(true);
    expect(canUpdate(row(ready, { me: 'p2' }))).toBe(false);
    expect(row({ ...ready, online: false }).appReady).toBe('');
    expect(row({ version: 'new', app: { version: '0.1.17', ready: '' } }).appReady).toBe('');
  });
});

describe('pairingFrom', () => {
  it('counts the code from the reply, not the daemon clock', () => {
    const r = { code: 'C', expires_at: '2000-01-01T00:00:00Z', expires_in_s: 120, web_link: 'https://h/#pair=C', fingerprint: '' };
    expect(pairingFrom(r, now)).toEqual({ code: 'C', expiresAt: now + 120_000, link: r.web_link, fingerprint: '' });
  });
});

describe('deviceRows load', () => {
  it("gives the master's row the master device's load, and a lent row its own", () => {
    const rows = deviceRows({
      devices: [
        dev('dm', {
          master: true,
          online: true,
          agents: { working: 5, total: 12 },
          cpu_pct: 44,
          mem_pct: 58,
          version: '0.43.0',
          update_to: null,
        }),
        dev('d1', { kind: 'mac', online: false, version: '0.42.1', update_to: '0.43.0' }),
        dev('phone', { kind: 'ios' }),
      ],
      nodes: [node('m', { self: true, master: true })],
      agents: [],
      opts: { me: 'p1', here: null, paused: false },
    });
    expect(rows[0].load).toMatchObject({ device: 'dm', cpu: 44, mem: 58, agents: { working: 5, total: 12 }, version: '0.43.0' });
    expect(rows.find((r) => r.id === 'd1')?.load).toMatchObject({ device: 'd1', online: false, updateTo: '0.43.0' });
    expect(rows.find((r) => r.id === 'phone')?.load).toMatchObject({ version: null, cpu: null });
  });
});

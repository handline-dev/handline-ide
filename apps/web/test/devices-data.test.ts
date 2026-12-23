import { describe, expect, it } from 'vitest';
import type { Device, Node } from '@handline/client';
import { afterMain, canUpdate, deviceRows, hasUpdate, isStale, updatableRows } from '#src/settings/data/devices.ts';
import { failedLine } from '#src/ui/toastFailed.ts';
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
  on: true,
  blockers: [],
  workspaces: 1,
  updating: null,
  ...o,
});
const master = node('n-master', { name: 'ron-mbp', master: true, self: true });
const opts = { me: 'p1', here: null, now };

describe('deviceRows', () => {
  it("puts the master's own Mac first with its switch as its device's may says and its blockers, and marks it here when the app is no paired device", () => {
    const [m] = deviceRows({ devices: [], nodes: [master], opts });
    expect(m).toMatchObject({ id: 'n-master', master: true, here: true, mine: false, on: true, state: 'on' });
    const own = dev('d-own', { kind: 'mac', master: true, may: ['update', 'switch', 'rename'] });
    expect(deviceRows({ devices: [own], nodes: [master], opts })[0]).toMatchObject({ id: 'd-own', here: true, mine: true });
    const blockers = [{ kind: 'login' as const, text: 'No Claude login', agents: [], all: true }];
    expect(deviceRows({ devices: [], nodes: [{ ...master, on: false, blockers }], opts })[0]).toMatchObject({
      on: false,
      state: 'off',
      blockers,
    });
  });

  it("marks the master here, not the app's own pairing, when the app runs on the master's machine", () => {
    const app = dev('d-app', { name: 'Handline desktop' });
    const rows = (onMaster: boolean) =>
      deviceRows({ devices: [app], nodes: [master], opts: { ...opts, here: 'd-app', onMaster } }).map((r) => [r.id, r.here]);
    expect(rows(true)).toEqual([
      ['n-master', true],
      ['d-app', false],
    ]);
    expect(rows(false)).toEqual([
      ['n-master', false],
      ['d-app', true],
    ]);
  });

  it("lists the master's own device once, as its node row by its device id, and not at all before node.status has it", () => {
    const own = dev('d-own', { kind: 'mac', master: true });
    expect(deviceRows({ devices: [own], nodes: [master], opts }).map((r) => r.id)).toEqual(['d-own']);
    expect(deviceRows({ devices: [own], nodes: [], opts })).toEqual([]);
  });

  it("joins a Mac's device to its node: its switch, online and what stops agents there", () => {
    const studio = dev('d-studio', { kind: 'mac' });
    const blockers = [{ kind: 'cli' as const, text: 'codex not installed', agents: ['ui'], all: false }];
    const rows = deviceRows({
      devices: [studio],
      nodes: [master, node('n-studio', { device: 'd-studio', blockers })],
      opts,
    });
    expect(rows[1]).toMatchObject({ id: 'd-studio', runner: true, on: true, state: 'on', blockers });
  });

  it('tells offline, off and starting apart, offline first', () => {
    const at = (on: boolean, n: Partial<Node> | null, o: Partial<Device> = {}) =>
      deviceRows({
        devices: [dev('d', { kind: 'mac', ...o })],
        nodes: n ? [node('n', { device: 'd', on, ...n })] : [],
        opts,
      })[0].state;
    const on = true;
    const off = false;
    expect(at(off, {})).toBe('off');
    expect(at(off, null)).toBe('off');
    expect(at(off, null, { connected: false })).toBe('offline');
    expect(at(on, { online: false, last_seen: iso(5) })).toBe('offline');
    expect(at(on, { online: false, last_seen: null }, { connected: false })).toBe('starting');
  });

  it('gives a phone or a browser no switch, and lets only its own person set a Mac', () => {
    const rows = deviceRows({
      devices: [dev('phone', { kind: 'ios' }), dev('bob-mac', { kind: 'mac', person: 'p2' })],
      nodes: [],
      opts,
    });
    expect(rows.find((r) => r.id === 'phone')).toMatchObject({ runner: false, on: null, state: 'connected' });
    expect(rows.find((r) => r.id === 'bob-mac')).toMatchObject({ runner: true, mine: false });
  });

  it("reads the caller's controls from the daemon's may, not from the person", () => {
    const rows = deviceRows({
      devices: [
        dev('d-own', { kind: 'mac', master: true, person: 'p2', may: ['update'] }),
        dev('mine', { kind: 'mac', person: 'p2', may: ['update', 'switch', 'rename'] }),
        dev('bobs', { kind: 'mac', person: 'p1', may: ['remove'] }),
      ],
      nodes: [master],
      opts,
    });
    expect(rows.map((r) => [r.id, r.mine, r.may])).toEqual([
      ['d-own', false, ['update']],
      ['mine', true, ['update', 'switch', 'rename']],
      ['bobs', false, ['remove']],
    ]);
  });
});

describe('a Mac on another build', () => {
  const m = { ...master, version: 'new' };
  const row = (n: Partial<Node>, o: { person?: string; may?: Device['may'] } = {}) =>
    deviceRows({
      devices: [dev('d', { kind: 'mac', person: o.person ?? 'p1', may: o.may ?? ['update'] })],
      nodes: [m, node('n', { device: 'd', version: 'old', ...n })],
      opts,
    }).find((r) => r.id === 'd')!;
  it("is behind while online on a version that is not the master's", () => {
    expect(row({}).behind).toBe(true);
    expect(row({ version: 'new' }).behind).toBe(false);
    expect(row({ online: false }).behind).toBe(false);
    expect(row({ version: undefined }).behind).toBe(false);
  });
  it("takes the master's build by itself on the owner's machine; else its own person updates it", () => {
    expect(row({})).toMatchObject({ updating: true });
    expect(canUpdate(row({}))).toBe(false);
    const bobs = row({ person: 'p2' }, { person: 'p2' });
    expect(bobs.updating).toBe(false);
    expect(canUpdate(bobs)).toBe(true);
    expect(canUpdate(row({ person: 'p2' }, { person: 'p2', may: [] }))).toBe(false);
  });
  it('says an app version ready on a Mac online, which its own person may have installed', () => {
    const ready = { version: 'new', app: { version: '0.1.16', ready: '0.1.17' } };
    expect(row(ready).appReady).toBe('0.1.17');
    expect(canUpdate(row(ready))).toBe(true);
    expect(canUpdate(row(ready, { may: ['switch', 'remove'] }))).toBe(false);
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

describe('hasUpdate', () => {
  it('is the version an Update installs, and none on a master whose device the caller does not see', () => {
    const behind = { ...master, version: '0.42.1', update_to: '0.43.0' };
    const row = (devices: Device[], n: Node) => deviceRows({ devices, nodes: [n], opts })[0];
    const own = dev('d-own', { kind: 'mac', master: true });
    expect(hasUpdate(row([own], behind))).toBe(true);
    expect(hasUpdate(row([], behind))).toBe(false);
    expect(hasUpdate(row([own], { ...behind, update_to: null }))).toBe(false);
  });
});

describe('failedLine', () => {
  it("keeps a keyed write's refusal, which comes as a sentence, and says no answer only for an empty one", () => {
    expect(failedLine('Did not change', 'the update is preparing now')).toBe('Did not change: the update is preparing now');
    expect(failedLine('Did not change', '')).toBe('Did not change: no answer from Handline');
  });
});

describe('afterMain', () => {
  const rowsWith = (main: Partial<Node>, lent: Partial<Node>) =>
    deviceRows({
      devices: [dev('d1', { kind: 'mac' })],
      nodes: [node('n-master', { name: 'mac', master: true, self: true, ...main }), node('n1', { device: 'd1', ...lent })],
      opts: { me: 'p1', here: null, now },
    });
  it('names what a machine level with the main takes once the main updates', () => {
    const rows = rowsWith({ version: '1.2.0', update_to: '1.3.0+abc' }, { version: '1.2.0' });
    expect(afterMain(rows[1], rows)).toEqual({ version: '1.3.0', main: 'mac' });
  });
  it('is null for the main, a machine on another version, an offline one, or a main with nothing to take', () => {
    const rows = rowsWith({ version: '1.2.0', update_to: '1.3.0' }, { version: '1.1.0' });
    expect(afterMain(rows[0], rows)).toBeNull();
    expect(afterMain(rows[1], rows)).toBeNull();
    const off = rowsWith({ version: '1.2.0', update_to: '1.3.0' }, { version: '1.2.0', online: false });
    expect(afterMain(off[1], off)).toBeNull();
    const still = rowsWith({ version: '1.2.0', update_to: null }, { version: '1.2.0' });
    expect(afterMain(still[1], still)).toBeNull();
  });
});

describe('updatableRows', () => {
  const rowsWith = (lent: Partial<Node>) =>
    deviceRows({
      devices: [dev('d-own', { kind: 'mac', master: true }), dev('d1', { kind: 'mac', may: ['update'] })],
      nodes: [
        node('n-master', { name: 'mac', master: true, self: true, version: '1.2.0', update_to: '1.3.0' }),
        node('n1', { device: 'd1', ...lent }),
      ],
      opts: { me: 'p1', here: null, now, owner: true },
    });
  const ids = (rows: ReturnType<typeof rowsWith>) => updatableRows(rows).map((r) => r.id);
  it('takes a machine with an update, and none already updating, so a second Update all sends nothing', () => {
    expect(ids(rowsWith({ version: '1.1.0', update_to: '1.2.0' }))).toContain('d1');
    expect(ids(rowsWith({ version: '1.1.0', update_to: '1.2.0', updating: { phase: 'downloading', fraction: 0.75 } }))).not.toContain('d1');
  });
  it('leaves out a machine that follows the main by itself (After main)', () => {
    expect(ids(rowsWith({ version: '1.2.0', update_to: '1.3.0' }))).not.toContain('d1');
  });
});

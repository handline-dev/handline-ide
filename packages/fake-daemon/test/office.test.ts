import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Event, OfficeLayout } from '@handline/client';
import { setup, until } from '#src/helpers.ts';

const layout = (w: number): OfficeLayout => ({
  v: 1,
  w,
  d: 3,
  wallH: 2,
  entry: [1, 3],
  flip: false,
  floor: { x0: 0, z0: 0, x1: w, z1: 3 },
  fixed: [],
  fixed_solid: [],
  pieces: [{ id: 'p1', kind: 'sofa', args: {}, shift: [0, 0], solid: [], bounds: { x0: 0, z0: 0, x1: 1, z1: 1 } }],
  next: 1,
});

test('an office keeps what was offered till a change arranges it, then keeps that, and each step tells the office topic', async () => {
  const { daemon, client } = setup();
  await client.start();
  const seen: Event[] = [];
  client.onEvent((e) => seen.push(e));
  await client.subscribe(['office']);
  const workspace = daemon.spaces.list()[0].key;
  const get = () => client.call('office.get', { workspace });
  assert.deepEqual(await get(), { ...(await get()), version: 0, arranged: false, layout: null });
  await client.call('office.offer', { workspace, layout: layout(4), request_id: 'o-1' });
  await client.call('office.offer', { workspace, layout: layout(4), request_id: 'o-2' });
  assert.equal((await get()).version, 1);
  await client.call('office.change', { workspace, base: 1, ops: [{ op: 'move', piece: 'p1', by: [2, 1] }], request_id: 'o-3' });
  await client.call('office.offer', { workspace, layout: layout(5), request_id: 'o-4' });
  const now = await get();
  assert.deepEqual([now.version, now.arranged, now.layout?.w, now.layout?.pieces[0].shift], [2, true, 4, [2, 1]]);
  await until(() => seen.filter((e) => e.type === 'office.changed').length === 2, 'office.changed');
  client.close();
});

test('a change places a kind, refuses one onto another, and its undo puts the office back', async () => {
  const { daemon, client } = setup();
  await client.start();
  const workspace = daemon.spaces.list()[0].key;
  await client.call('office.offer', {
    workspace,
    layout: { ...layout(4), d: 4, floor: { x0: 0, z0: 0, x1: 4, z1: 4 } },
    request_id: 'o-1',
  });
  const placed = await client.call('office.change', {
    workspace,
    base: 1,
    ops: [{ op: 'place', kind: 'desk', at: [5, 5] }],
    request_id: 'o-2',
  });
  assert.deepEqual(placed.placed, ['p2']);
  const onDesk = client.call('office.change', {
    workspace,
    base: 2,
    ops: [{ op: 'place', kind: 'sofa', at: [5, 6] }],
    dry_run: true,
    request_id: 'o-3',
  });
  await assert.rejects(onDesk, /p3 would stand on something/);
  await client.call('office.undo', { workspace, change: Number(placed.change), request_id: 'o-4' });
  assert.deepEqual(
    (await client.call('office.get', { workspace })).layout?.pieces.map((p) => p.id),
    ['p1'],
  );
  client.close();
});

test('a thing hangs on a board as the founder, a full easel refuses another, and it comes down', async () => {
  const { daemon, client } = setup();
  await client.start();
  const workspace = daemon.spaces.list()[0].key;
  const easel = { id: 'p2', kind: 'easel', args: {}, shift: [0, 0], solid: [], bounds: { x0: 2, z0: 0, x1: 2.4, z1: 0.3 } };
  await client.call('office.offer', { workspace, layout: { ...layout(4), pieces: [...layout(4).pieces, easel] }, request_id: 'h-1' });
  const pin = { kind: 'picture' as const, ref: 'a1', title: 'Plan' };
  await client.call('office.change', { workspace, base: 1, ops: [{ op: 'hang', piece: 'p2', pin }], request_id: 'h-2' });
  const hung = (await client.call('office.get', { workspace })).layout?.pieces[1].pins;
  assert.deepEqual(
    hung?.map((p) => [p.id, p.kind, p.by]),
    [['h1', 'picture', 'human']],
  );
  await assert.rejects(
    client.call('office.change', { workspace, base: 2, ops: [{ op: 'hang', piece: 'p2', pin }], request_id: 'h-3' }),
    /full/,
  );
  await client.call('office.change', { workspace, base: 2, ops: [{ op: 'unhang', piece: 'p2', pin_id: 'h1' }], request_id: 'h-4' });
  assert.deepEqual((await client.call('office.get', { workspace })).layout?.pieces[1].pins, []);
  client.close();
});

test('a placed desk takes the first seat no desk has, and the desks after a removed one move up a seat', async () => {
  const { daemon, client } = setup();
  await client.start();
  const workspace = daemon.spaces.list()[0].key;
  const desk = (id: string, seat: number, x: number) => ({
    id,
    kind: 'desk',
    args: { x: 0, z: 0.73, seat },
    shift: [x, 0],
    solid: [],
    bounds: { x0: 0, z0: 0.34, x1: 0.734, z1: 1.04 },
  });
  const pieces = [desk('p1', 0, 0), desk('p2', 2, 1), desk('p3', 3, 2)];
  const floor = { x0: 0, z0: 0, x1: 6, z1: 6 };
  await client.call('office.offer', { workspace, layout: { ...layout(6), d: 6, floor, pieces, next: 3 }, request_id: 's-1' });
  const seats = async () =>
    Object.fromEntries((await client.call('office.get', { workspace })).layout!.pieces.map((p) => [p.id, p.args.seat]));
  await client.call('office.change', { workspace, base: 1, ops: [{ op: 'place', kind: 'desk', at: [4, 4] }], request_id: 's-2' });
  assert.deepEqual(await seats(), { p1: 0, p2: 2, p3: 3, p4: 1 });
  await client.call('office.change', { workspace, base: 2, ops: [{ op: 'remove', piece: 'p2' }], request_id: 's-3' });
  assert.deepEqual(await seats(), { p1: 0, p3: 2, p4: 1 });
  client.close();
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Event, OfficeLayout, OfficeOp, RpcError } from '@handline/client';
import type { HangPlace } from '@handline/contract';
import { second, setup, until } from '#src/helpers.ts';
import { newSession } from '#src/session.ts';
import { HANG_SEEDS } from '#src/seeds-hang.ts';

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
  assert.deepEqual(await get(), { ...(await get()), version: 0, arranged: false, layout: layout(4) });
  await client.call('office.offer', { workspace, layout: layout(4), request_id: 'o-2' });
  assert.equal((await get()).version, 0);
  await client.call('office.offer', { workspace, layout: layout(5), request_id: 'o-3' });
  assert.equal((await get()).version, 1);
  await client.call('office.change', { workspace, base: 1, ops: [{ op: 'move', piece: 'p1', by: [2, 1] }], request_id: 'o-4' });
  await client.call('office.offer', { workspace, layout: layout(6), request_id: 'o-5' });
  const now = await get();
  assert.deepEqual([now.version, now.arranged, now.layout?.w, now.layout?.pieces[0].shift], [2, true, 5, [2, 1]]);
  const versions = () => seen.filter((e) => e.type === 'office.changed').map((e) => e.data?.version);
  await until(() => versions().length >= 3, 'office.changed');
  assert.deepEqual(versions(), [0, 1, 2]);
  client.close();
});

test('a change places a kind, refuses one onto another, its undo puts the office back and an undo of that undo brings it again', async () => {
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
    base: 0,
    ops: [{ op: 'place', kind: 'sofa', at: [5, 5] }],
    request_id: 'o-2',
  });
  assert.deepEqual(placed.placed, ['p2']);
  const onIt = client.call('office.change', {
    workspace,
    base: 1,
    ops: [{ op: 'place', kind: 'sofa', at: [6, 5] }],
    dry_run: true,
    request_id: 'o-3',
  });
  await assert.rejects(onIt, /p3 would stand on something/);
  const undone = await client.call('office.undo', { workspace, change: Number(placed.change), request_id: 'o-4' });
  assert.deepEqual(
    (await client.call('office.get', { workspace })).layout?.pieces.map((p) => p.id),
    ['p1'],
  );
  await client.call('office.undo', { workspace, change: Number(undone.change), request_id: 'o-5' });
  assert.deepEqual(
    (await client.call('office.get', { workspace })).layout?.pieces.map((p) => p.id),
    ['p1', 'p2'],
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
  await client.call('office.change', { workspace, base: 0, ops: [{ op: 'hang', piece: 'p2', pin }], request_id: 'h-2' });
  const hung = (await client.call('office.get', { workspace })).layout?.pieces[1].pins;
  assert.deepEqual(
    hung?.map((p) => [p.id, p.kind, p.by]),
    [['h1', 'picture', 'p1']],
  );
  await assert.rejects(
    client.call('office.change', { workspace, base: 1, ops: [{ op: 'hang', piece: 'p2', pin }], request_id: 'h-3' }),
    /full/,
  );
  await client.call('office.change', { workspace, base: 1, ops: [{ op: 'unhang', piece: 'p2', pin_id: 'h1' }], request_id: 'h-4' });
  assert.deepEqual((await client.call('office.get', { workspace })).layout?.pieces[1].pins, []);
  client.close();
});

/** A new workspace, so its lead is its only agent, with an office of `w` by 6 m offered, nothing in it. */
async function bare(w: number) {
  const { daemon, client, net } = setup();
  await client.start();
  await client.call('workspace.create', { name: 'desks', request_id: 'w-1' });
  const workspace = () => daemon.spaces.list().find((x) => x.name === 'desks')!.key;
  await until(() => daemon.sessions.has('desks'), 'the lead');
  let n = 0;
  const request_id = () => `d-${++n}`;
  const ws = workspace();
  const room = { ...layout(w), d: 6, floor: { x0: 0, z0: 0, x1: w, z1: 6 }, pieces: [], next: 0 };
  await client.call('office.offer', { workspace: ws, layout: room, request_id: request_id() });
  const get = () => client.call('office.get', { workspace: ws });
  const change = async (ops: OfficeOp[]) =>
    client.call('office.change', { workspace: ws, base: (await get()).version, ops, request_id: request_id() });
  const seats = async () =>
    Object.fromEntries((await get()).layout!.pieces.filter((p) => p.kind === 'desk').map((p) => [p.id, p.args.seat]));
  const join = async (name: string) => {
    await client.call('agent.create', { workspace: ws, name, request_id: request_id() });
    await until(() => daemon.sessions.get(`desks.${name}`)?.state === 'idle', `${name} made`);
  };
  const changes = async () => (await client.call('office.changes', { workspace: ws })).changes;
  const call = (method: 'office.reset' | 'office.restore') => client.call(method, { workspace: ws, request_id: request_id() });
  const undo = (id: number) => client.call('office.undo', { workspace: ws, change: id, request_id: request_id() });
  const layoutNow = async () => (await get()).layout!;
  return { daemon, net, client, workspace: ws, change, seats, join, changes, call, undo, layoutNow };
}
const desk = (col: number): OfficeOp => ({ op: 'place', kind: 'desk', at: [col, 5] });

test('a desk removed is alone in its change, though the seats after it move up', async () => {
  const { client, change, seats, changes } = await bare(8);
  await change([desk(0), desk(6), desk(12)]);
  await change([{ op: 'remove', piece: 'p1' }]);
  assert.deepEqual(await seats(), { p2: 0, p3: 1 });
  assert.deepEqual((await changes())[0].pieces, [{ id: 'p1', kind: 'desk' }]);
  client.close();
});

test('an undo takes back its own pieces and leaves later ones; the seat it frees is given again', async () => {
  const { client, change, seats, undo } = await bare(8);
  const ids: number[] = [];
  for (const col of [0, 6, 12]) ids.push(Number((await change([desk(col)])).change));
  await undo(ids[1]);
  assert.deepEqual(await seats(), { p1: 0, p3: 2 });
  await change([desk(6)]);
  assert.deepEqual(await seats(), { p1: 0, p3: 2, p4: 1 });
  const removed = Number((await change([{ op: 'remove', piece: 'p3' }])).change);
  await change([desk(16)]);
  await assert.rejects(undo(removed), /p3 would share a seat with p5: undo the later change that added a desk first/);
  await change([{ op: 'move', piece: 'p1', by: [0, 3] }]);
  await assert.rejects(undo(ids[0]), /p1 changed since: undo the later change first/);
  client.close();
});

test('an office keeps a desk for each agent, a temp not counted', async () => {
  const { daemon, client, change, seats, join, undo } = await bare(8);
  await join('ui');
  const s = daemon.sessions.get('desks')!;
  daemon.sessions.set('desks.temp', newSession({ ...s.fx, name: 'desks.temp', view: { hired_from: 'desks' } }, daemon.iso()));
  const placed = await change([desk(0), desk(6), desk(12)]);
  await change([{ op: 'remove', piece: 'p3' }]);
  const few = /the team has 2 agents: the office keeps 2 desks at least/;
  await assert.rejects(change([{ op: 'remove', piece: 'p2' }]), few);
  assert.deepEqual(await seats(), { p1: 0, p2: 1 });
  await undo(Number(placed.change) + 1);
  await assert.rejects(undo(Number(placed.change)), few);
  client.close();
});

test('an agent who joins an arranged office gets a desk; one taken back stays away until someone else joins', async () => {
  const { client, change, seats, join, changes, undo } = await bare(8);
  await change([desk(0)]);
  await join('ui');
  assert.deepEqual(await seats(), { p1: 0, p2: 1 });
  const [made] = await changes();
  assert.deepEqual([made.by, made.said, made.pieces], ['p1', 'A desk for ui', [{ id: 'p2', kind: 'desk' }]]);
  await undo(made.id);
  assert.deepEqual(await seats(), { p1: 0 });
  await join('docs');
  assert.deepEqual(Object.values(await seats()), [0, 1, 2]);
  assert.deepEqual(
    (await changes()).slice(0, 2).map((c) => c.said),
    ['A desk for docs', 'A desk for ui'],
  );
  client.close();
});

test('an arrangement brought back gets the desks it is short, but not one taken back, and none past its room', async () => {
  const { client, change, seats, join, changes, call, undo } = await bare(1.6);
  await change([desk(0)]);
  await join('ui');
  await undo((await changes())[0].id);
  await call('office.reset');
  await call('office.restore');
  assert.deepEqual(await seats(), { p1: 0 });
  await call('office.reset');
  const before = (await changes()).length;
  for (let i = 0; i < 16; i++) await join(`more${i}`);
  assert.equal((await changes()).length, before); // nobody arranged it now
  await call('office.restore');
  const desks = Object.values(await seats());
  assert.ok(desks.length > 2 && desks.length < 18, `${desks.length} desks`);
  assert.deepEqual(desks, [...desks.keys()]);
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
  await client.call('office.change', { workspace, base: 0, ops: [{ op: 'place', kind: 'desk', at: [4, 4] }], request_id: 's-2' });
  assert.deepEqual(await seats(), { p1: 0, p2: 2, p3: 3, p4: 1 });
  await client.call('office.change', { workspace, base: 1, ops: [{ op: 'remove', piece: 'p2' }], request_id: 's-3' });
  assert.deepEqual(await seats(), { p1: 0, p3: 2, p4: 1 });
  client.close();
});

test('a turn turns a piece a quarter clockwise as shown about its square, three as kept when mirrored, refuses a kind that does not turn, and undoes', async () => {
  const { daemon, client } = setup();
  await client.start();
  const workspace = daemon.spaces.list()[0].key;
  const desk = { id: 'p2', kind: 'cooler', args: {}, shift: [2, 0], solid: [], bounds: { x0: 0, z0: 0, x1: 1, z1: 1 } };
  const offered = (flip: boolean) => ({ ...layout(4), flip, pieces: [...layout(4).pieces, desk], next: 2 });
  await client.call('office.offer', { workspace, layout: offered(false), request_id: 'o-1' });
  const turn = (base: number, piece: string, id: string) =>
    client.call('office.change', { workspace, base, ops: [{ op: 'turn', piece }], request_id: id });
  const sofa = async () => (await client.call('office.get', { workspace })).layout!.pieces[0];
  const done = await turn(0, 'p1', 'o-2');
  const centre = 1.5 * 0.367;
  assert.deepEqual([(await sofa()).turn, (await sofa()).pivot], [1, [centre, centre]]);
  await assert.rejects(turn(1, 'p2', 'o-3'), /p2 does not turn/);
  await client.call('office.undo', { workspace, change: Number(done.change), request_id: 'o-4' });
  const back = await sofa();
  assert.deepEqual([back.turn, back.pivot], [undefined, undefined]);
  client.close();

  const flipped = setup();
  await flipped.client.start();
  const ws = flipped.daemon.spaces.list()[0].key;
  await flipped.client.call('office.offer', { workspace: ws, layout: offered(true), request_id: 'f-1' });
  await flipped.client.call('office.change', { workspace: ws, base: 0, ops: [{ op: 'turn', piece: 'p1' }], request_id: 'f-2' });
  assert.equal((await flipped.client.call('office.get', { workspace: ws })).layout!.pieces[0].turn, 3);
  flipped.client.close();
});

test('a turn is refused where the turned piece would stand on another', async () => {
  const { daemon, client } = setup();
  await client.start();
  const workspace = daemon.spaces.list()[0].key;
  const strip = { ...layout(4).pieces[0], solid: [{ x0: 0, z0: 0, x1: 1, z1: 0.3 }] };
  const box = {
    id: 'p2',
    kind: 'desk',
    args: {},
    shift: [0, 0],
    solid: [{ x0: 0.85, z0: 0.5, x1: 1.1, z1: 0.9 }],
    bounds: { x0: 0.85, z0: 0.5, x1: 1.1, z1: 0.9 },
  };
  await client.call('office.offer', { workspace, layout: { ...layout(4), pieces: [strip, box], next: 2 }, request_id: 'o-1' });
  const turn = client.call('office.change', { workspace, base: 0, ops: [{ op: 'turn', piece: 'p1' }], request_id: 'o-2' });
  await assert.rejects(turn, /p1 would stand on something/);
  client.close();
});

const link = { kind: 'link' as const, ref: 'https://example.com/board' };

test('a hang with no piece stands a screen for the link near the square in one change; one undo or the take down removes both', async () => {
  const { client, change, changes, undo, layoutNow } = await bare(8);
  const hung = await change([{ op: 'hang', pin: link, at: [6, 5] }]);
  const [stand] = (await layoutNow()).pieces;
  assert.deepEqual([hung.placed, stand.kind, stand.stand, stand.pins?.map((p) => p.ref)], [[stand.id], 'screen', true, [link.ref]]);
  assert.equal((await changes()).length, 1);
  await undo(Number(hung.change));
  assert.deepEqual((await layoutNow()).pieces, []);

  await change([{ op: 'hang', pin: { kind: 'picture', ref: 'a1' } }]);
  const [easel] = (await layoutNow()).pieces;
  assert.equal(easel.kind, 'easel');
  await change([{ op: 'unhang', piece: easel.id, pin_id: easel.pins![0].id }]);
  assert.deepEqual((await layoutNow()).pieces, []);
  client.close();
});

test('two files hung at one square stand on boards apart', async () => {
  const { client, change, layoutNow } = await bare(8);
  const file = (ref: string): OfficeOp => ({ op: 'hang', pin: { kind: 'file', ref }, at: [6, 5] });
  await change([file('a1'), file('a2')]);
  const [one, two] = (await layoutNow()).pieces.map((p) => p.shift);
  assert.notDeepEqual(one, two);
  client.close();
});

test('a hang with no piece is refused where nothing fits', async () => {
  const { client, change } = await bare(0.4);
  await assert.rejects(change([{ op: 'hang', pin: link }]), /there is no free place for a screen/);
  client.close();
});

test('a local picture hangs by its kept attachment id with the filename as its title', async () => {
  const { client, daemon, change, layoutNow, changes } = await bare(8);
  const path = '/allowed/screenshot.png';
  const data = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+ip1sAAAAASUVORK5CYII=', 'base64');
  daemon.uploads.localFiles.set(path, { mime: 'image/png', data });

  const hung = await change([{ op: 'hang', pin: { kind: 'picture', ref: path } }]);
  const [stand] = (await layoutNow()).pieces;
  const [pin] = stand.pins!;
  assert.deepEqual(hung.placed, [stand.id]);
  assert.match(pin.ref, /^[0-9a-f]{16}$/);
  assert.equal(pin.title, 'screenshot.png');
  assert.deepEqual((await changes())[0].ops[0].pin, { kind: 'picture', ref: pin.ref, title: pin.title });
  const attachment = await client.call('attachment.get', { id: pin.ref });
  assert.equal(attachment.mime, 'image/png');
  assert.equal(attachment.data, data.toString('base64'));
  client.close();
});

test("enabling office_hang lets a workspace's agent hang a link immediately", async () => {
  const { client, net, daemon, workspace, change, layoutNow } = await bare(8);
  const agent = second(daemon, net, { role: 'agent', client: 'desks' });
  await agent.start();
  assert.equal((await agent.call('office.get', { workspace })).may.hang, false);

  await client.call('workspace.rule.set', { workspace, key: 'office_hang', value: true, request_id: 'enable-hang' });
  const { settings, may, version } = await agent.call('office.get', { workspace });
  assert.equal(settings.hang, true);
  assert.deepEqual(may, { hang: true, arrange: false });
  const hung = await agent.call('office.change', { workspace, base: version, ops: [{ op: 'hang', pin: link }], request_id: 'hang-link' });
  const [stand] = (await layoutNow()).pieces;
  assert.equal(typeof hung.change, 'number');
  assert.equal(hung.proposal, undefined);
  assert.deepEqual(hung.placed, [stand.id]);
  assert.equal(stand.pins?.[0].by, 'desks');
  assert.equal(stand.pins?.[0].ref, link.ref);

  const ownerHang = await change([{ op: 'hang', pin: link }]);
  const ownerStand = (await layoutNow()).pieces.find(({ id }) => id === ownerHang.placed[0])!;
  const unhang = (piece: typeof stand) =>
    agent.call('office.change', {
      workspace,
      base: ownerHang.version,
      ops: [{ op: 'unhang', piece: piece.id, pin_id: piece.pins![0].id }],
      request_id: `unhang-${piece.id}`,
    });
  await assert.rejects(unhang(ownerStand), /only they or the owner take it down/);
  await unhang(stand);
  assert.deepEqual(
    (await layoutNow()).pieces.map(({ id }) => id),
    [ownerStand.id],
  );
  agent.close();
  client.close();
});

test("an agent's hang asks the owner with a card, and Allow hangs it by that agent; anything else of its is refused", async () => {
  const { client, net, daemon, workspace, layoutNow } = await bare(8);
  const agent = second(daemon, net, { role: 'agent', client: 'desks' });
  await agent.start();
  const { version } = await client.call('office.get', { workspace });
  const ask = (ops: OfficeOp[], request_id: string) => agent.call('office.change', { workspace, base: version, ops, request_id });
  await assert.rejects(ask([desk(0)], 'k-1'), /only the founder arranges/);
  const asked = await ask([{ op: 'hang', pin: link }], 'k-2');
  assert.deepEqual([asked.change, asked.placed, (await layoutNow()).pieces], [null, [], []]);
  await assert.rejects(ask([{ op: 'hang', pin: link }], 'k-3'), /already/);
  const card = (await client.call('proposal.list', {})).proposals.find((p) => p.id === asked.proposal)!;
  assert.deepEqual(
    [card.title, card.kind, card.diff, card.hang?.workspace, card.hang?.ref],
    [`Show ${link.ref} in Town`, 'hang', `link: ${link.ref}`, workspace, link.ref],
  );
  assert.equal(card.hang?.where, 'New screen by the door');
  const place = card.hang?.place;
  assert.equal(place?.stand, 'screen');
  assert.ok(place?.at);
  await client.call('proposal.decide', {
    proposal: card.id,
    decision: 'approve',
    subject: card.subject,
    hang_place: place,
    request_id: 'k-4',
  });
  assert.deepEqual(
    (await layoutNow()).pieces.map((p) => [p.kind, p.pins?.[0].by]),
    [['screen', 'desks']],
  );
  agent.close();
  client.close();
});

test('a local file on a hang proposal can be read, and asking for the same file again is refused', async () => {
  const { client, net, daemon, workspace } = await bare(8);
  const agent = second(daemon, net, { role: 'agent', client: 'desks' });
  await agent.start();
  const path = '/allowed/notes.txt';
  const data = Buffer.from('Notes');
  daemon.uploads.localFiles.set(path, { mime: 'text/plain', data });
  const { version } = await agent.call('office.get', { workspace });
  const ask = (request_id: string) =>
    agent.call('office.change', { workspace, base: version, ops: [{ op: 'hang', pin: { kind: 'file', ref: path } }], request_id });
  const asked = await ask('ask-file');
  await assert.rejects(ask('ask-file-again'), /asks the owner for this already/);
  const card = (await client.call('proposal.list', {})).proposals.find((p) => p.id === asked.proposal)!;
  assert.equal(card.hang?.title, 'notes.txt');
  assert.ok(card.hang?.file);
  assert.equal(card.hang.file.id, card.hang.ref);
  const attachment = await client.call('attachment.get', { id: card.hang.ref });
  assert.equal(attachment.data, data.toString('base64'));
  agent.close();
  client.close();
});

test('the hang preview seeds show the destination, no room and a stale square with its replacement', async () => {
  for (const [seed, expected] of [
    ['hang-preview', ['easel', 'screen', 'p2']],
    ['hang-preview-full', [undefined]],
    ['hang-preview-race', ['screen', 'screen']],
  ] as const) {
    const { client, daemon } = setup();
    HANG_SEEDS[seed](daemon);
    await client.start();
    try {
      const cards = async () => (await client.call('proposal.list', {})).proposals.filter((p) => p.kind === 'hang');
      const shown = await cards();
      assert.deepEqual(
        shown.map((p) => p.hang?.place?.stand ?? p.hang?.place?.piece),
        [...expected],
      );
      if (seed === 'hang-preview-full') assert.match(shown[0].hang?.place_error ?? '', /no free place for a screen/);
      if (seed !== 'hang-preview-race') continue;
      const allow = (p: (typeof shown)[number], request_id: string) =>
        client.call('proposal.decide', { proposal: p.id, decision: 'approve', subject: p.subject, hang_place: p.hang?.place, request_id });
      assert.deepEqual(shown[0].hang?.place, shown[1].hang?.place);
      const [first, second] = shown;
      const badPlace = (error: RpcError) => error.code === 'bad_request' && error.data?.field === 'hang_place';
      await assert.rejects(
        allow({ ...first, hang: { ...first.hang!, place: { stand: 'screen', at: [null, 4] } as unknown as HangPlace } }, 'malformed'),
        badPlace,
      );
      await assert.rejects(
        client.call('proposal.decide', {
          proposal: first.id,
          decision: 'reject',
          hang_place: first.hang?.place,
          request_id: 'reject-place',
        }),
        badPlace,
      );
      await allow(shown[0], 'first');
      const refreshed = (await cards()).find((p) => p.id === second.id);
      assert.ok(refreshed?.hang?.place);
      assert.notDeepEqual(refreshed.hang.place, second.hang?.place);
      await assert.rejects(allow({ ...second, subject: 'stale' }, 'stale-subject'), (error: RpcError) => {
        assert.equal(error.gate, 'proposal_changed');
        assert.deepEqual(error.data?.proposal, refreshed);
        return true;
      });
      await assert.rejects(allow(shown[1], 'stale'), /place to hang this changed/);
      const now = (await cards()).find((p) => p.id === shown[1].id);
      assert.equal(now?.state, 'open');
      assert.notDeepEqual(now?.hang?.place?.at, shown[1].hang?.place?.at);
    } finally {
      client.close();
    }
  }
});

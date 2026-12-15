import { test } from 'node:test';
import assert from 'node:assert/strict';
import { MOVED_MS } from '#src/web-remake.ts';
import { caller, setup } from '#test/web-tabs.ts';

const tick = () => new Promise((r) => setImmediate(r));
const air = { cluster: '', node: 'air' };
const go = (open: string, node?: string) =>
  ({ kind: 'webtab_go', open, tab: 'w1', url: 'http://localhost:8731/', ...(node ? { node } : {}) }) as const;

test('an agent goes to an address: its page stays where that loads in its session, else the window makes it anew and the tab keeps its agent', async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  await tick();
  t.calls.length = 0;
  t.forwarded.length = 0;
  t.tabs.notice(go('o1'));
  await tick();
  assert.deepEqual(t.asked, [[3, 'http://localhost:8731/', 'mini']], "an agent of the master's: its node");
  assert.deepEqual(
    t.calls.map(([m, p]) => [m, p.open]),
    [['webtab.set', 'o1']],
  );
  assert.deepEqual(t.notices.at(-1), { ...go('o1', 'mini'), stays: true }, 'the window makes nothing');
  assert.deepEqual(t.machines.at(-1), [3, { cluster: '', node: 'mini' }]);

  t.session.right = false;
  t.calls.length = 0;
  t.tabs.notice(go('o2', 'air'));
  await tick();
  assert.deepEqual(t.notices.at(-1), go('o2', 'air'));
  await t.tabs.astray({ id: 3 }, 'http://localhost:8731/');
  assert.equal(t.asked.at(-1)?.[2], 'air', 'the agent moved to another machine since it was given the tab');
  t.emit('destroyed'); // the old page goes, then the window says so, then the new one shows
  await t.tabs.show(caller, { tab: 'w1', id: null });
  assert.equal(t.calls.length, 0, 'the daemon keeps the tab meanwhile');
  await t.tabs.show(caller, { tab: 'w1', id: 5 });
  assert.deepEqual(
    t.calls.map(([m, p]) => [m, p.open]),
    [['webtab.set', 'o2']],
  );
  assert.equal(t.tabs.elsewhere('w1'), true, 'the agent drives it still');
  t.emit('destroyed');
  assert.equal(t.calls.at(-1)?.[0], 'webtab.drop', 'a page that goes later takes its tab');
});

test('a tab whose page was never made anew goes: closed by the person, let go of, or asked for again', async () => {
  const ends = {
    closed: (t: ReturnType<typeof setup>) => t.tabs.show(caller, { tab: 'w1', id: null, closed: true }),
    'let go of': (t: ReturnType<typeof setup>) => t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: null }),
    'asked for again': (t: ReturnType<typeof setup>) => t.tabs.notice(go('o2')),
  };
  for (const [how, end] of Object.entries(ends)) {
    const t = setup();
    await t.tabs.show(caller, { tab: 'w1', id: 3 });
    t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
    t.session.right = false;
    t.tabs.notice(go('o1'));
    await tick();
    await t.tabs.show(caller, { tab: 'w1', id: null });
    t.calls.length = 0;
    await end(t);
    const drops = t.calls.filter(([m]) => m === 'webtab.drop').map(([, p]) => !!p.closed);
    assert.deepEqual(drops, [how === 'closed'], how);
  }
});

test('a page the person just took is not made anew under them', async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: 'Ann' });
  await tick();
  t.session.right = false;
  t.forwarded.length = 0;
  t.tabs.notice(go('o1'));
  await tick();
  assert.deepEqual(t.forwarded, []);
});

test("a loopback address is refused in a page outside its agent's machine's session, and only there", async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.session.right = false;
  assert.equal(await t.tabs.astray({ id: 3 }, 'http://localhost:8731/'), null, 'no agent drives it');
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann', node: 'air' });
  await tick();
  assert.match(
    (await t.tabs.astray({ id: 3 }, 'http://localhost:8731/')) ?? '',
    /localhost:8731 in this page is not on the machine you run on/,
  );
  assert.deepEqual(t.asked.at(-1), [3, 'http://localhost:8731/', 'air']);
  assert.equal(await t.tabs.astray({ id: 3 }, 'https://example.com/'), null);
  t.session.right = true;
  assert.equal(await t.tabs.astray({ id: 3 }, 'http://127.0.0.1:8731/'), null);
  assert.match(
    (await t.tabs.astray({ id: 3 }, 'http://0.0.0.0:8731/a')) ?? '',
    /^0\.0\.0\.0:8731 .* hl browser open http:\/\/127\.0\.0\.1:8731\/a does$/,
  );
  assert.match((await t.tabs.astray({ id: 3 }, 'http://[::]:8731/')) ?? '', /hl browser open http:\/\/\[::1\]:8731\/ does$/);
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann', node: 'mini' });
  assert.equal(await t.tabs.astray({ id: 3 }, 'http://0.0.0.0:8731/a'), null, "this Mac's own agent");
});

test("a page's machine is taken from the window's word on it, and again while its endpoint is being made", async () => {
  const t = setup();
  await Promise.all([
    t.tabs.show(caller, { tab: 'w1', id: 3, open: 'o1' }),
    t.tabs.show(caller, { tab: 'w1', id: 3, on: air }),
    t.tabs.show(caller, { tab: 'w1', id: 3, on: null }),
    t.tabs.show(caller, { tab: 'w1', id: 3, on: { node: 4 } }),
  ]);
  assert.deepEqual(t.machines, [[3, null]], 'the latest, once the tab has its page');
  await t.tabs.show(caller, { tab: 'w1', id: 3, on: air });
  assert.deepEqual(t.machines.at(-1), [3, air]);
  assert.deepEqual(
    t.calls.map(([m, p]) => [m, p.open]),
    [['webtab.set', 'o1']],
  );
});

test("a page that went by itself to its machine's address is made anew there, and the tab keeps its agent and its hold", async () => {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3, on: air });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann', node: 'air' });
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: 'Ann' });
  await tick();
  t.calls.length = 0;
  t.notices.length = 0;
  t.tabs.move(3, 'http://localhost:8731/cb');
  t.tabs.move(3, 'http://localhost:8731/again');
  t.tabs.move(9, 'http://localhost:8731/');
  assert.deepEqual(t.notices, [{ kind: 'webtab_move', tab: 'w1', url: 'http://localhost:8731/cb', on: air }]);
  t.emit('destroyed');
  await t.tabs.show(caller, { tab: 'w1', id: null });
  assert.equal(t.calls.length, 0);
  await t.tabs.show(caller, { tab: 'w1', id: 5 });
  assert.deepEqual(
    t.calls.map(([m, p]) => [m, p.tab, p.open]),
    [['webtab.set', 'w1', undefined]],
  );
  assert.equal(t.tabs.elsewhere('w1'), true, 'the agent has it still');
  assert.ok(!t.forwarded.includes('webtab_resumed'), 'the person has it still');
});

test('a page that went on before its tab was told of is still moved, its machine said only once the tab has it', async () => {
  const t = setup();
  // @ts-expect-error the fixture's deps, which the guard answers a waiting request from
  t.tabs.d.told = () => t.tabs.move(3, 'http://localhost:8731/cb');
  await t.tabs.show(caller, { tab: 'w1', id: 3, on: air });
  assert.deepEqual(t.notices, [{ kind: 'webtab_move', tab: 'w1', url: 'http://localhost:8731/cb', on: air }]);
  await t.tabs.show(caller, { tab: 'w1', id: null });
  assert.ok(!t.calls.some(([m]) => m === 'webtab.drop'), 'the tab is kept for its new page');
});

test('an agent that goes on while its page is made anew is answered by the page that comes, or by the old one when none does', async (ctx) => {
  ctx.mock.timers.enable({ apis: ['setTimeout'] });
  const moving = async () => {
    const t = setup();
    await t.tabs.show(caller, { tab: 'w1', id: 3, on: air });
    t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann', node: 'air' });
    await tick();
    t.calls.length = 0;
    t.tabs.move(3, 'http://localhost:8731/cb');
    return t;
  };
  const opens = (t: ReturnType<typeof setup>) => t.calls.map(([m, p]) => [m, p.open]).filter(([m, o]) => m !== 'webtab.set' || o);
  const t = await moving();
  await t.tabs.show(caller, { tab: 'w1', id: null });
  t.tabs.notice(go('o1', 'air'));
  await tick();
  assert.deepEqual(opens(t), [], 'the tab is kept');
  await t.tabs.show(caller, { tab: 'w1', id: 5 });
  await tick();
  assert.deepEqual(opens(t), [['webtab.set', 'o1']]);
  assert.equal(t.asked.at(-1)?.[0], 5);

  const w = await moving(); // it goes on while the ask's session is readied
  await w.tabs.show(caller, { tab: 'w1', id: 5, on: air });
  w.calls.length = 0;
  w.tabs.notice(go('o1', 'air'));
  w.tabs.move(5, 'http://localhost:8731/cb');
  await tick();
  assert.deepEqual(opens(w), []);
  await w.tabs.show(caller, { tab: 'w1', id: 3 });
  await tick();
  assert.deepEqual(opens(w), [['webtab.set', 'o1']]);

  const u = await moving(); // the window makes nothing
  u.tabs.notice(go('o1', 'air'));
  await tick();
  assert.deepEqual(opens(u), []);
  ctx.mock.timers.tick(MOVED_MS);
  await tick();
  assert.deepEqual(opens(u), [['webtab.set', 'o1']]);

  const v = await moving();
  await v.tabs.show(caller, { tab: 'w1', id: null });
  ctx.mock.timers.tick(MOVED_MS);
  assert.deepEqual(opens(v), [['webtab.drop', undefined]], 'a tab left with no page goes');
});

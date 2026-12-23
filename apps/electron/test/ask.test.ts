import { test } from 'node:test';
import assert from 'node:assert/strict';
import { askQuit, askToMove, guardQuit, quitDetail, quitQuietly, type Ask } from '#src/ask.ts';

/** An Ask that records what it showed and answers with the button given (and the checkbox). */
const answer = (response: number, { checkboxChecked = false } = {}) => {
  const shown: Parameters<Ask>[0][] = [];
  const ask: Ask = async (o) => {
    shown.push(o);
    return { response, checkboxChecked };
  };
  return { ask, shown };
};

test('Quit asks while the daemon runs, says it and the working agents keep running, Quit the default', async () => {
  const a = answer(0);
  assert.deepEqual(await askQuit({ running: true, working: 3, skip: false, ask: a.ask }), { quit: true, dontAsk: false });
  const o = a.shown[0];
  assert.equal(o.detail, 'Handline service keeps running · 3 working');
  assert.deepEqual(o.buttons, ['Quit', 'Cancel']);
  assert.equal(o.defaultId, 0);
  assert.equal(o.checkboxLabel, "Don't show again");
  assert.equal(quitDetail(0), 'Handline service keeps running');
  assert.deepEqual(await askQuit({ running: true, working: 1, skip: false, ask: answer(1).ask }), { quit: false, dontAsk: false });
});

test('Don’t show again is remembered from a Quit; once kept, and with no daemon running, nothing is asked', async () => {
  assert.deepEqual(await askQuit({ running: true, working: 2, skip: false, ask: answer(0, { checkboxChecked: true }).ask }), {
    quit: true,
    dontAsk: true,
  });
  assert.deepEqual(await askQuit({ running: true, working: 2, skip: false, ask: answer(1, { checkboxChecked: true }).ask }), {
    quit: false,
    dontAsk: false,
  });
  const kept = answer(1);
  assert.deepEqual(await askQuit({ running: true, working: 2, skip: true, ask: kept.ask }), { quit: true, dontAsk: false });
  const none = answer(1);
  assert.deepEqual(await askQuit({ running: false, working: 0, skip: false, ask: none.ask }), { quit: true, dontAsk: false });
  assert.equal(kept.shown.length + none.shown.length, 0);
});

test('every quit the person starts asks first; Cancel keeps the app; a quit the app makes itself asks nothing', async () => {
  let handler: ((e: { preventDefault(): void }) => void) | undefined;
  const quits: string[] = [];
  const app = {
    on: (_: 'before-quit', f: typeof handler) => void (handler = f),
    quit: () => {
      quits.push('quit');
      return handler!({ preventDefault: () => quits.push('prevented') });
    },
  };
  let reply = false;
  let asked = 0;
  guardQuit(app, async () => {
    asked++;
    return reply;
  });
  app.quit(); // Cmd-Q: asked, Cancel
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(quits.splice(0), ['quit', 'prevented']);
  reply = true;
  app.quit(); // asked, Quit: the app quits for real
  await new Promise((r) => setImmediate(r));
  assert.deepEqual(quits.splice(0), ['quit', 'prevented', 'quit']);
  assert.equal(asked, 2);
  quitQuietly(app); // an update's relaunch
  assert.deepEqual(quits.splice(0), ['quit']);
  assert.equal(asked, 2);
});

test('Move asks once outside Applications: Move moves, Do Not Move keeps it and Don’t ask again is remembered; nothing is asked when placed or silenced', async () => {
  const run = async (o: { misplaced: boolean; skip: boolean }, a: ReturnType<typeof answer>) => {
    let moves = 0;
    const r = await askToMove({
      ...o,
      ask: a.ask,
      move: () => {
        moves++;
        return true;
      },
    });
    return { r, moves, shown: a.shown };
  };
  const moved = await run({ misplaced: true, skip: false }, answer(0, { checkboxChecked: true }));
  assert.deepEqual([moved.moves, moved.r], [1, { dontAsk: false }]);
  assert.deepEqual(moved.shown[0].buttons, ['Move to Applications Folder', 'Do Not Move']);
  assert.equal(moved.shown[0].checkboxLabel, "Don't ask again");
  const kept = await run({ misplaced: true, skip: false }, answer(1));
  assert.deepEqual([kept.moves, kept.r], [0, { dontAsk: false }]);
  const never = await run({ misplaced: true, skip: false }, answer(1, { checkboxChecked: true }));
  assert.deepEqual([never.moves, never.r], [0, { dontAsk: true }]);
  for (const o of [
    { misplaced: false, skip: false },
    { misplaced: true, skip: true },
  ]) {
    const n = await run(o, answer(0));
    assert.deepEqual([n.moves, n.shown.length], [0, 0]);
  }
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { caller, setup } from '#test/web-tabs.ts';

const tick = () => new Promise((r) => setImmediate(r));

/** A page the person holds, whose give-back waits for finish, as the daemon does while it empties the password fields. */
async function givingBack() {
  const t = setup();
  await t.tabs.show(caller, { tab: 'w1', id: 3 });
  t.tabs.notice({ kind: 'webtab_user', tab: 'w1', agent: 'gp.ann' });
  await tick();
  t.emit('before-mouse-event', { type: 'mouseDown' });
  await tick();
  const tabs = t.tabs as unknown as { d: { call: (m: string, p: Record<string, unknown>) => Promise<unknown> } };
  const call = tabs.d.call;
  let finish = () => {};
  tabs.d.call = async (m, p) => {
    const said = await call(m, p);
    if (m === 'webtab.continue') await new Promise<void>((r) => (finish = r));
    return said;
  };
  t.tabs.outside(null);
  const count = (method: string) => t.calls.filter(([m]) => m === method).length;
  const paused = () => t.forwarded.filter((k) => k === 'webtab_held' || k === 'webtab_resumed').at(-1) === 'webtab_held';
  return {
    ...t,
    count,
    paused,
    press: () => t.emit('before-mouse-event', { type: 'mouseDown' }),
    finish: async () => {
      finish();
      await tick();
    },
  };
}

test('a press back into a page being given back is told to the daemon, and the page stays paused', async () => {
  const t = await givingBack();
  t.press();
  t.press();
  assert.equal(t.count('webtab.held'), 2, 'told once more');
  await t.finish();
  assert.equal(t.paused(), true);
  t.tabs.outside(null);
  assert.equal(t.count('webtab.continue'), 2, 'still theirs to give back by leaving it');
});

test('a press after the daemon let go, ahead of its word of that, leaves the page paused', async () => {
  const t = await givingBack();
  t.press();
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: null });
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: 'Ann' });
  await t.finish();
  assert.equal(t.paused(), true);
  t.tabs.outside(null);
  assert.equal(t.count('webtab.continue'), 2);
});

test("a page another device takes while it is given back stays paused, the watch's to end", async () => {
  const t = await givingBack();
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: 'Ann' });
  await t.finish();
  assert.equal(t.paused(), true);
  t.tabs.outside(null);
  assert.equal(t.count('webtab.continue'), 1, 'a press here does not end it');
  t.tabs.notice({ kind: 'webtab_holder', tab: 'w1', name: null });
  assert.equal(t.paused(), false);
});

test('a page pressed back into and left again while it is given back is given back once more', async () => {
  const t = await givingBack();
  t.press();
  t.tabs.outside(null);
  assert.equal(t.count('webtab.continue'), 1, 'not before the first is answered');
  await t.finish();
  assert.equal(t.count('webtab.continue'), 2);
  await t.finish();
  assert.equal(t.paused(), false);
});

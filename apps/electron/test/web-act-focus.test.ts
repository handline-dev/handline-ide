import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ACT_MS, focusActs, personIn } from '#src/web-act-focus.ts';

function fakePage(id = 7) {
  const s = { destroyed: false, held: true };
  const said: boolean[] = [];
  const sendCommand = async (_m: string, p?: object) => void said.push((p as { enabled: boolean }).enabled);
  const page = { id, isDestroyed: () => s.destroyed, debugger: { sendCommand } };
  return { page, said, s, acts: () => focusActs(page, { held: () => s.held }) };
}
const done = async () => undefined;

test('a page acts focused from an input until no command came for a while; the next input has it again', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const { said, acts } = fakePage();
  const a = acts();
  await a.run('other', done);
  assert.deepEqual(said, [], 'a read alone does not');
  await a.run('input', done);
  t.mock.timers.tick(ACT_MS - 1);
  await a.run('other', done);
  t.mock.timers.tick(ACT_MS - 1);
  assert.deepEqual(said, [true]);
  t.mock.timers.tick(1);
  assert.deepEqual(said, [true, false]);
  await a.run('input', done);
  assert.deepEqual(said, [true, false, true]);
  a.end();
  t.mock.timers.tick(ACT_MS);
  assert.deepEqual(said, [true, false, true, false]);
});

test('a command that runs long does not run the time out', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const { said, acts } = fakePage();
  const a = acts();
  await a.run('input', done);
  let go = () => {};
  const long = a.run('other', () => new Promise<void>((r) => (go = r)));
  t.mock.timers.tick(ACT_MS * 2);
  assert.deepEqual(said, [true]);
  go();
  await long;
  t.mock.timers.tick(ACT_MS);
  assert.deepEqual(said, [true, false]);
});

test('the person pressing elsewhere ends it at once, in the window or in another page; in the page itself it goes on', async () => {
  const { page, said, acts } = fakePage();
  const a = acts();
  await a.run('input', done);
  personIn(page, 'press');
  assert.deepEqual(said, [true]);
  personIn(null, 'press');
  assert.deepEqual(said, [true, false]);
  await a.run('input', done);
  personIn({ id: 8 }, 'press');
  assert.deepEqual(said, [true, false, true, false]);
});

test("the person's first key in a place ends it; writing on there does not close what the agent opens", async () => {
  const { page, said, acts } = fakePage();
  const a = acts();
  for (const place of [null, { id: 8 }]) {
    said.length = 0;
    personIn(page, 'press');
    await a.run('input', done);
    personIn(place, 'key');
    assert.deepEqual(said, [true, false]);
    await a.run('input', done);
    personIn(place, 'key');
    assert.deepEqual(said, [true, false, true]);
    a.end();
  }
});

test("the person's first key back from another app ends it", async () => {
  const { said, acts } = fakePage();
  const a = acts();
  personIn(null, 'press');
  personIn(null, 'away');
  await a.run('input', done);
  personIn(null, 'key');
  assert.deepEqual(said, [true, false]);
});

test('two who act on a page: it acts focused until both are done', async () => {
  const { said, acts } = fakePage();
  const [a, b] = [acts(), acts()];
  await a.run('input', done);
  await b.run('input', done);
  a.end();
  assert.ok(!said.includes(false));
  b.end();
  assert.equal(said.at(-1), false);
});

test('a page gone, or taken by its developer tools, is told nothing', async () => {
  for (const lost of ['destroyed', 'held'] as const) {
    const { said, s, acts } = fakePage();
    const a = acts();
    await a.run('input', done);
    s[lost] = lost === 'destroyed';
    a.end();
    assert.deepEqual(said, [true], lost);
  }
});

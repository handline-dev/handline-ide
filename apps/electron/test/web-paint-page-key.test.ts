import { test } from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { pageTakes } from '#src/web-paint/page-key.ts';

const CMD = { metaKey: true };

/** A page's frame, and a key pressed in it: the person's, or one the page makes itself. */
function setup() {
  const page = new EventTarget();
  const context: vm.Context = vm.createContext({
    addEventListener: page.addEventListener.bind(page),
    removeEventListener: page.removeEventListener.bind(page),
    setTimeout,
  });
  context.window = context;
  const press = (key: string, by: object, { isTrusted = true } = {}) => {
    const e = Object.assign(new Event('keydown', { cancelable: true }), { key, ...by });
    Object.defineProperty(e, 'isTrusted', { value: isTrusted });
    page.dispatchEvent(e);
  };
  return { page, press, frame: { executeJavaScript: async (code: string) => vm.runInContext(code, context) as unknown } };
}

test('a page takes a browser key by preventing it, in any of its listeners', async () => {
  const t = setup();
  assert.equal(await pageTakes(t.frame, () => t.press('[', CMD)), false);
  t.page.addEventListener('keydown', (e) => e.preventDefault());
  assert.equal(await pageTakes(t.frame, () => t.press('[', CMD)), true);
});

test("the answer is about that key: not Cmd's own press, a letter still on its way, or a key the page makes", async () => {
  const t = setup();
  t.page.addEventListener('keydown', (e) => (e as Event & { key: string }).key === '[' && e.preventDefault());
  const taken = await pageTakes(t.frame, () => {
    t.press('Meta', CMD);
    t.press('a', {});
    t.press('b', CMD, { isTrusted: false });
    t.press('[', CMD);
  });
  assert.equal(taken, true);
});

test('a key the page stopped before anyone heard it is its own', async () => {
  const t = setup();
  t.page.addEventListener('keydown', (e) => e.stopImmediatePropagation());
  assert.equal(await pageTakes(t.frame, () => t.press('[', CMD)), true);
});

test('a page that hangs still gets the key, and keeps it', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  let sent = 0;
  const said = pageTakes({ executeJavaScript: () => new Promise(() => undefined) }, () => sent++);
  t.mock.timers.tick(2000);
  assert.equal(await said, true);
  assert.equal(sent, 1);
});

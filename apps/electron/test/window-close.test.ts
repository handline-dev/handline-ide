import assert from 'node:assert/strict';
import { test } from 'node:test';
import { appPage, closeChord, closeRuleForAll, type ClosableWindow } from '#src/window-close.ts';

const ORIGIN = 'http://127.0.0.1:4100';
type KeyListener = (e: { preventDefault(): void }, input: Record<string, unknown>) => void;

function windowAt(url: string) {
  const s = { url, closed: 0, listener: null as KeyListener | null };
  const w: ClosableWindow = {
    close: () => void s.closed++,
    webContents: { getURL: () => s.url, on: (_ev, f) => void (s.listener = f as KeyListener) },
  };
  const key = (input: Record<string, unknown>) => {
    let prevented = false;
    s.listener?.({ preventDefault: () => void (prevented = true) }, { type: 'keyDown', ...input });
    return prevented;
  };
  return { s, w, key };
}

test('the close chord is Cmd-W on a Mac and Ctrl-W elsewhere, by letter or by the W place on a non-Latin layout', () => {
  const k = (input: Record<string, unknown>, { mac = true } = {}) => closeChord({ type: 'keyDown', ...input }, { mac });
  assert.equal(k({ key: 'w', meta: true }), true);
  assert.equal(k({ key: 'ц', code: 'KeyW', meta: true }), true);
  assert.equal(k({ key: 'w', control: true }, { mac: false }), true);
  for (const input of [
    { key: 'w', meta: true, shift: true },
    { key: 'w', meta: true, alt: true },
    { key: 'w', control: true },
    { key: ',', code: 'KeyW', meta: true },
  ])
    assert.equal(k(input), false, JSON.stringify(input));
  assert.equal(k({ key: 'w', meta: true }, { mac: false }), false);
  assert.equal(closeChord({ type: 'keyUp', key: 'w', meta: true }, { mac: true }), false);
});

test("every window the app creates gets the rule: a foreign page's window closes on Cmd-W, the app page's keeps the key", () => {
  let made: ((e: unknown, w: ClosableWindow) => void) | null = null;
  closeRuleForAll({ on: (_ev, f) => void (made = f) }, { origin: ORIGIN, mac: true });
  closeRuleForAll({ on: () => assert.fail('the rule is given once per run') }, { origin: ORIGIN, mac: true });
  const popup = windowAt('https://accounts.example.com/signin');
  const main = windowAt(`${ORIGIN}/agents`);
  made!(null, popup.w);
  made!(null, main.w);
  assert.equal(popup.key({ key: 'w', meta: true, shift: true }), false);
  assert.equal(popup.key({ key: 'w', meta: true }), true);
  assert.equal(popup.s.closed, 1);
  assert.equal(main.key({ key: 'w', meta: true }), false);
  assert.equal(main.s.closed, 0);
  popup.s.url = `${ORIGIN}/`; // judged by what it shows at the key
  assert.equal(popup.key({ key: 'w', meta: true }), false);
  main.s.url = ''; // nothing loaded yet
  assert.equal(main.key({ key: 'w', meta: true }), false);
});

test('only the exact app origin is the app page', () => {
  assert.equal(appPage(`${ORIGIN}/x`, ORIGIN), true);
  assert.equal(appPage('http://127.0.0.1:4101/x', ORIGIN), false);
  assert.equal(appPage('about:blank', ORIGIN), false);
  assert.equal(appPage('', ORIGIN), false);
});

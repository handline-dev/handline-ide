// Whether a page took a browser key (Cmd+[ in an editor that indents by it), as a browser asks before it acts on the key itself:
// Electron does not say, so a listener put in the focused frame before the key goes tells whether the page prevented it.

/** The part of a page's frame (Electron's WebFrameMain) this uses. */
export interface KeyFrame {
  executeJavaScript(code: string): Promise<unknown>;
}

/** How long, in the page, a key may still come: one the page stopped before the listener (it has its own on the window) is its own. */
const COME_MS = 300;
/** How long a page may take to answer: one that hangs, or a frame that went away, never does. */
const ANSWER_MS = 2000;

/** Hears the next key pressed with Cmd, Ctrl or Alt, once the page's own listeners ran. */
const LISTEN = `(() => {
  const name = Symbol.for('browserKey');
  window[name]?.stop();
  let say;
  const taken = new Promise((r) => (say = r));
  const hear = (e) => {
    if (!e.isTrusted || !(e.metaKey || e.ctrlKey || e.altKey) || ['Meta', 'Control', 'Alt', 'Shift'].includes(e.key)) return;
    stop();
    setTimeout(() => say(e.defaultPrevented));
  };
  const stop = () => removeEventListener('keydown', hear, true);
  addEventListener('keydown', hear, true);
  window[name] = { taken, stop };
})()`;
const ASK = `(() => {
  const name = Symbol.for('browserKey');
  const key = window[name];
  if (!key) return false; // the page went elsewhere before it had the key
  return Promise.race([key.taken, new Promise((r) => setTimeout(() => r(true), ${COME_MS}))]).finally(() => {
    key.stop();
    if (window[name] === key) delete window[name];
  });
})()`;

/** Gives the frame's page a key by `send` and answers whether the page took it; a page that does not answer keeps the key. */
export async function pageTakes(frame: KeyFrame, send: () => void): Promise<boolean> {
  const answer = (code: string) => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const late = new Promise<'late'>((r) => (timer = setTimeout(() => r('late'), ANSWER_MS)));
    const said = frame.executeJavaScript(code).catch(() => 'late');
    return Promise.race([said, late]).finally(() => clearTimeout(timer));
  };
  const listening = await answer(LISTEN);
  send();
  return listening === 'late' || (await answer(ASK)) !== false;
}

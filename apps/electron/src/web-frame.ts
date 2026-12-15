// The frame of a web tab's page that has the page's own focus, wherever the person's is, and whether a key or text reached it. DevTools
// gives the page's keys to whatever has the window's focus, the person's composer too; a frame's own session keeps them in that frame.
import type { Send } from '#src/devtools-input.ts';

/** `session`: the DevTools session of a frame from another site, which runs in its own process; undefined in the page's own. */
export interface FocusedFrame {
  session: string | undefined;
  /** Runs an expression in the frame, in a world of its own, as the person's own act. */
  run(expression: string): Promise<unknown>;
  end(): Promise<void>;
}

/** How long the page has to say where its focus is, or to take a key. */
export const FRAME_MS = 5000;
export const ARRIVE_MS = 1000;
const NO_ANSWER = 'the page did not answer';
const WORLD = 'handline-input';
const ACTIVE = `let el = document.activeElement; while (el?.shadowRoot?.activeElement) el = el.shadowRoot.activeElement;`; // copy-ok: runs in the page
const FOCUSED_FRAME = `(() => { ${ACTIVE} return /^i?frame$/i.test(el?.tagName ?? '') ? el : null; })()`;

const timeout = <T>(p: Promise<T>, what: string): Promise<T> => {
  let timer: ReturnType<typeof setTimeout>;
  const late = new Promise<never>((_, no) => (timer = setTimeout(() => no(new Error(what)), FRAME_MS)));
  return Promise.race([p, late]).finally(() => clearTimeout(timer));
};

type Evaluated = { result?: { objectId?: string; value?: unknown }; exceptionDetails?: { text?: string } };

/** Follows the page's focus down its frames. `end` lets go of the sessions it opened on the way. */
export async function focusedFrame(send: Send): Promise<FocusedFrame> {
  const undo: (() => Promise<unknown>)[] = [];
  let ended = false;
  const end = async () => {
    ended = true;
    for (const f of undo.splice(0).reverse()) await f().catch(() => undefined); // the frame is gone, its session with it
  };
  /** Stops a walk whose wait is over, letting go of what it was given since. */
  const over = async () => {
    if (!ended) return;
    await end();
    throw new Error(NO_ANSWER);
  };
  const world = async (frameId: string, session?: string) =>
    ((await send('Page.createIsolatedWorld', { frameId, worldName: WORLD }, session)) as { executionContextId: number }).executionContextId;
  const enter = async (frameId: string, parent?: string) => {
    const auto = (autoAttach: boolean) =>
      send('Target.setAutoAttach', { autoAttach, waitForDebuggerOnStart: false, flatten: true, filter: [{ type: 'iframe' }] }, parent);
    await auto(true); // a frame can be attached to only once this has found it
    undo.push(() => auto(false));
    await over();
    const { sessionId } = (await send('Target.attachToTarget', { targetId: frameId, flatten: true }, parent)) as { sessionId: string };
    undo.push(() => send('Target.detachFromTarget', { sessionId }, parent));
    await over();
    return sessionId;
  };
  const walk = async (): Promise<FocusedFrame> => {
    let session: string | undefined;
    let frameId = ((await send('Page.getFrameTree', {})) as { frameTree: { frame: { id: string } } }).frameTree.frame.id;
    for (;;) {
      let contextId: number;
      try {
        contextId = await world(frameId, session);
      } catch {
        session = await enter(frameId, session); // not in this process: from another site
        contextId = await world(frameId, session);
      }
      const at = session;
      const found = (await send('Runtime.evaluate', { contextId, expression: FOCUSED_FRAME }, at)) as Evaluated;
      const run = async (expression: string) => {
        const r = (await send(
          'Runtime.evaluate',
          { contextId, expression, awaitPromise: true, returnByValue: true, userGesture: true },
          at,
        )) as Evaluated;
        if (r.exceptionDetails) throw new Error(r.exceptionDetails.text ?? 'the page refused it');
        return r.result?.value;
      };
      const objectId = found.result?.objectId;
      if (!objectId) return { session, run, end };
      const { node } = (await send('DOM.describeNode', { objectId }, at)) as { node: { frameId?: string } };
      if (!node.frameId) return { session, run, end };
      frameId = node.frameId;
    }
  };
  try {
    return await timeout(walk(), NO_ANSWER);
  } catch (e) {
    void end();
    throw e;
  }
}

/** What became of a key or text given: the frame took it, did not, or stopped answering with it (it moved the page on, or opened a
 * dialog). */
export type Arrived = 'taken' | 'lost' | 'gone';

/** Runs an expression in the frame that marks where it is, gives the input, and reads from `heard` whether the frame took it. */
async function listened(frame: FocusedFrame, given: { listen: string; give: () => Promise<void>; heard: string }): Promise<Arrived> {
  await timeout(frame.run(given.listen), NO_ANSWER);
  const gave = given.give();
  await Promise.race([gave, timeout(gave, NO_ANSWER).catch(() => undefined)]); // a dialog it opened holds the answer back
  return timeout(frame.run(given.heard), NO_ANSWER).then(
    (v) => (v === true ? 'taken' : 'lost'),
    () => 'gone',
  );
}

/** Whether a key given to the frame came to it as a keydown, by the browser's own count: a page's listener may stop the event before
 * another hears it. */
export const keyArrives = (frame: FocusedFrame, give: () => Promise<void>) =>
  listened(frame, {
    listen: `void (globalThis.keys = performance.eventCounts.get('keydown'))`,
    give,
    heard: `new Promise((tell) => {
      const until = Date.now() + ${ARRIVE_MS};
      const look = () =>
        performance.eventCounts.get('keydown') > globalThis.keys ? tell(true) : Date.now() > until ? tell(false) : setTimeout(look, 5);
      look();
    })`,
  });

/** Whether something in the frame took the text given: it had input, or the page took it in input's place (an editor of its own). Text
 * given where nothing takes it fires beforeinput all the same. A page may stop either before another listener hears it, so the browser's
 * count says whether it came. */
export const textArrives = (frame: FocusedFrame, give: () => Promise<void>) =>
  listened(frame, {
    listen: `(() => { ${ACTIVE}
      const n = (type) => performance.eventCounts.get(type);
      const got = (globalThis.got = { n, before: n('beforeinput'), input: n('input') });
      addEventListener('beforeinput', (e) => (got.event = e), { capture: true, once: true });
      el?.editContext?.addEventListener('textupdate', () => (got.edited = true), { once: true });
    })()`,
    give,
    heard: `(() => {
      const { n, before, input, event, edited } = globalThis.got;
      return Boolean(n('input') > input || edited || (n('beforeinput') > before && (!event || event.defaultPrevented)));
    })()`,
  });

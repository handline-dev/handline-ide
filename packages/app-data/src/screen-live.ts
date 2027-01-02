// One agent's screen source, watched (screen.attach until unmounted): its newest frame, who holds it, whether the agent uses it, and what it last did.
import { useEffect, useState } from 'react';
import { useStore } from '@handline/app-react';
import { newOperationId } from '#src/send-ops.ts';
import {
  SAME_NETWORK_ONLY,
  type ScreenBox,
  type ScreenFrame,
  type ScreenHolder,
  type ScreenInput,
  type ScreenSource,
} from '@handline/client';

/** The latest act with a box; `over` once an act without one came after it. */
export type Action = { kind: string; box: ScreenBox; n: number; over?: boolean };
export type Watched = {
  frame: ScreenFrame | null;
  holder: ScreenHolder | null;
  action: Action | null;
  /** The latest act, with a box or without one; null once it is ACT_MS old. */
  act: { kind: string; n: number } | null;
  /** When the latest act came in, null before any. */
  actedAt: string | null;
  ended: boolean;
  failed: string;
};

const ACT_MS = 10_000;

/** Views open per source on this client: the daemon is told to stop only when the last one closes. */
const views = new Map<string, number>();

const EMPTY: Watched = { frame: null, holder: null, action: null, act: null, actedAt: null, ended: false, failed: '' };

/** `attempt`: a new number watches afresh, from nothing. */
export function useScreen(agent: string, source: ScreenSource | null, attempt = 0): Watched {
  const store = useStore();
  const [w, setW] = useState<Watched & { key: string }>({ ...EMPTY, key: '' });
  const key = source ? `${agent}/${source}` : '';
  const shown = `${key}#${attempt}`;
  useEffect(() => {
    if (!source) return;
    let live = true;
    let n = 0;
    let aging: ReturnType<typeof setTimeout> | undefined;
    const set = (f: (w: Watched) => Partial<Watched>) =>
      live &&
      setW((p) => {
        const was = p.key === shown ? p : EMPTY;
        return { ...was, ...f(was), key: shown };
      });
    const off = store.client.screen.add((e) => {
      if (e.agent !== agent || e.source !== source) return;
      if (e.kind === 'screen_frame') set(() => ({ frame: { data: e.data, width: e.width, height: e.height } }));
      else if (e.kind === 'screen_holder') set(() => ({ holder: e.holder }));
      else if (e.kind === 'screen_ended') set(() => ({ ended: true }));
      else acted(e.act, e.box);
    });
    function acted(kind: string, box: ScreenBox | null) {
      const act = { kind, n: ++n };
      const actedAt = new Date().toISOString();
      set((p) => ({ act, actedAt, action: box ? { ...act, box } : p.action && { ...p.action, over: true } }));
      clearTimeout(aging);
      aging = setTimeout(() => set(() => ({ act: null })), ACT_MS);
    }
    const attach = () =>
      store.client
        .call('screen.attach', { agent, source })
        .then((s) => set(() => ({ frame: s.frame, holder: s.holder, ended: false, failed: '' })))
        .catch((e: unknown) =>
          set((p) => {
            const failed = (e as Error).message;
            // On the relay now: the last picture would look live.
            return { failed, frame: failed === SAME_NETWORK_ONLY ? null : p.frame };
          }),
        );
    views.set(key, (views.get(key) ?? 0) + 1);
    void attach();
    const back = store.client.onResume(() => void attach()); // a new connection watches nothing yet
    return () => {
      live = false;
      clearTimeout(aging);
      off();
      back();
      const left = (views.get(key) ?? 1) - 1;
      if (left) views.set(key, left);
      else {
        views.delete(key);
        void store.client.call('screen.detach', { agent, source }).catch(() => {});
      }
    };
  }, [store, agent, source, key, shown]);
  return w.key === shown ? w : EMPTY;
}

/** screen.input for the person who holds the source; a refusal is left to the holder notice. */
export function useScreenInput(agent: string, source: ScreenSource) {
  const store = useStore();
  return (event: ScreenInput) =>
    void store.client.call('screen.input', { agent, source, event, request_id: newOperationId() }).catch(() => {});
}

/** screen.input as a promise, for a press whose refusal its button shows. */
export function useScreenPress(agent: string, source: ScreenSource) {
  const store = useStore();
  return (event: ScreenInput) => store.client.call('screen.input', { agent, source, event, request_id: newOperationId() });
}

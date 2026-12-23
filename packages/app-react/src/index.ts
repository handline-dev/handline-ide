// React bindings for the shared store. No JSX, so the package is plain .ts that Vite and Metro compile as it is.
import {
  createContext,
  createElement,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from 'react';
import { restOfAgent, type Activity, type Store } from '@handline/app-core/shared';
import { RpcError } from '@handline/client';

const StoreContext = createContext<Store | null>(null);

/** Gives the tree one store, and starts it. The caller builds the store (and its client), so each app picks its own transport. `connect`
 * false leaves it unstarted (the app has already said why). A daemon that cannot be reached is tried again, and `unreachable` and `lost`
 * say so for the screens to draw, never a notice; one that refuses this client (protocol) is said in `error` and not tried again. */
export function DaemonProvider(props: { store: Store; where?: string; retryMs?: number; connect?: boolean; children?: ReactNode }) {
  const { store, where, retryMs = 2000, connect = true } = props;
  useEffect(() => {
    if (!connect) return;
    let done = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const boot = () =>
      store.start().then(
        () => {
          store.setUnreachable(false);
          store.dismissError();
        },
        (e) => {
          if (done) return;
          const fatal = e instanceof RpcError && e.code === 'protocol';
          store.setUnreachable(!fatal); // before the words, so a screen reading both never takes a retry for a refusal
          if (fatal) store.fail(e.reason ?? e.message);
          else timer = setTimeout(boot, retryMs);
        },
      );
    void boot();
    return () => {
      done = true;
      clearTimeout(timer);
      store.stop();
    };
  }, [store, where, retryMs, connect]);
  return createElement(StoreContext.Provider, { value: store }, props.children);
}

export function useStore(): Store {
  const store = useContext(StoreContext);
  if (!store) throw new Error('useStore needs a DaemonProvider above it');
  return store;
}

/** Reads something from the store and draws again when the store changes. `select` runs on every change and should be cheap; the result is
 * kept while the store's `version` is the same, so it may build new objects. */
export function useSelector<T>(select: (s: Store) => T): T {
  const store = useStore();
  const version = useSyncExternalStore(
    (cb) => store.subscribe(cb),
    () => store.version,
  );
  const last = useRef<{ store: Store; version: number; value: T } | null>(null);
  if (!last.current || last.current.store !== store || last.current.version !== version)
    last.current = { store, version, value: select(store) };
  return last.current.value;
}

/** Like `useSelector`, but draws again only when the selected value changes (by `Object.is`), not on every store change. For a flag, a name
 * or a number; a value the store changes in place would not be noticed. */
export function useSelected<T extends string | number | boolean | null | undefined>(select: (s: Store) => T): T {
  const store = useStore();
  const pick = useRef(select);
  pick.current = select;
  const subscribe = useCallback((cb: () => void) => store.subscribe(cb), [store]);
  return useSyncExternalStore(subscribe, () => pick.current(store));
}

/** Who this window is and what the daemon said at hello: read through the store version, so a render is never left with the values from before the hello. */
export const useMe = () => useSelected((s) => s.me);
/** This browser's device id from the handshake, when it is a paired device. */
export const useThisDevice = () => useSelected((s) => s.device);
export const useHello = () => useSelector((s) => s.client.hello);

/** The current time, updated every `ms` (a minute by default; null: not updated), so relative times stay true. */
export function useNow(ms: number | null = 60_000): number {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (ms === null) return;
    const id = setInterval(() => setNow(Date.now()), ms);
    return () => clearInterval(id);
  }, [ms]);
  return now;
}
export { keptStore } from '#src/keptStore.ts';
export { KeptScope, type KeptOptions, kept, sweepKept, useKept, setKeptStorage } from '#src/kept.ts';

/** `act` as the agent's prompt cache has it (restOfAgent), drawn again the moment the cache ends. */
export function useRest(act: Activity, cacheUntil: string | null | undefined): Activity {
  const at = cacheUntil ? Date.parse(cacheUntil) : 0;
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!at) return;
    const left = Math.max(at - Date.now(), 0);
    const t = setTimeout(() => setNow(Date.now()), Math.min(left + 50, 2 ** 31 - 1));
    return () => clearTimeout(t);
  }, [at]);
  return restOfAgent(act, cacheUntil, now);
}

// The clusters this Mac joined (the desktop shell's list), each with a store of its own kept connected beside this Mac's, and the scope
// that makes a subtree read one of them. This Mac's own cluster is id ''.
import { Store, type ShellCluster } from '@handline/app-core/shared';
import { DataProvider, DataScope, makeQueryClient, replaceEqualDeep, useData, useQueries } from '@handline/app-data';
import { DaemonProvider, useSelected, useStore } from '@handline/app-react';
import { DaemonClient, DIRECT_MS, RECONNECT, webSocketTransport } from '@handline/client';
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';
import { shell } from '#src/shell.ts';
import { useShellClusters } from '#src/shell-values.ts';
import { orRelay, patience, within } from '#src/connection/cluster.ts';
import { TabId } from '#src/persist/tabState.ts';
import { pressedIn, scopeModals } from '#src/ui/modal.tsx';

export type Joined = ShellCluster & { store: Store; queries: ReturnType<typeof makeQueryClient> };
const daemonIdOf = (cluster: ShellCluster) => cluster.daemon || `cluster:${cluster.id}`;

const JoinedContext = createContext<Joined[]>([]);
/** Whether this Mac's own home joined the cluster whose board the page shows (the shell lists it as ''). */
const OwnJoinedContext = createContext(false);
export const useOwnJoined = () => useContext(OwnJoinedContext);
/** Whether the shell has said which clusters are joined (at once outside the shell). */
const ReadyContext = createContext(true);
/** The cluster a subtree reads: '' for this Mac's. */
const HereContext = createContext('');
/** This Mac's own daemon, so a subtree inside a joined cluster's scope can read this Mac's again. */
type Home = { store: Store; queries: ReturnType<typeof makeQueryClient>; daemon: string };
const HomeContext = createContext<Home | null>(null);

/** The clusters this Mac joined, in the shell's order; none outside the desktop shell. */
export const useJoined = () => useContext(JoinedContext);
export const useJoinedReady = () => useContext(ReadyContext);
/** The cluster the subtree reads: '' for this Mac's own. */
export const useCluster = () => useContext(HereContext);

/** Keeps a store connected for each joined cluster (its DataProvider keeps its cache current) and gives the list to the tree. */
export function JoinedClusters({ children }: { children: ReactNode }) {
  const list = useShellClusters();
  const [made, setMade] = useState<{ from: ShellCluster[] | null; joined: Joined[] }>({ from: null, joined: [] });
  const had = useRef(new Map<string, Joined>());
  // One store per cluster, kept while it is joined: its master's address or token changing makes a new one. The shell sends the list
  // again at each state change of this Mac's daemon: one equal to the list in use changes nothing.
  useEffect(() => {
    if (!list || (made.from && replaceEqualDeep(made.from, list) === made.from)) return;
    const next = list.flatMap((c): Joined[] => {
      if (c.id === '') return []; // the page's own board
      const h = had.current.get(c.id);
      if (h && c.reachable && !h.reachable) h.store.client.retryNow(); // the shell reached its master again
      if (h && h.daemon === c.daemon && h.token === c.token) return [{ ...h, name: c.name, relay: c.relay, reachable: c.reachable }];
      const wait = patience(DIRECT_MS);
      const connect = async (signal: AbortSignal) => {
        const direct = () =>
          c.daemon ? within((s) => webSocketTransport(c.daemon, s), wait.doorMs(), signal) : Promise.reject(new Error('No direct door'));
        const relay = () => had.current.get(c.id)?.relay ?? null; // as the shell says it then
        return (await wait.of(orRelay({ direct, relay, open: (u) => webSocketTransport(u, signal) }))).transport;
      };
      const client = new DaemonClient({ client: 'web-pc', token: c.token, connect, reconnect: { ...RECONNECT, tryMs: wait.tryMs } });
      return [{ ...c, store: new Store(client), queries: makeQueryClient() }];
    });
    had.current = new Map(next.map((j) => [j.id, j]));
    setMade({ from: list, joined: next });
  }, [list, made.from]);
  const joined = made.joined;
  // Outside the shell nothing is joined; in it, the tree waits for the first list's stores, and stays mounted through every later list.
  const ready = !shell()?.onClusters || made.from !== null;
  const ownJoined = list?.some((c) => c.id === '') ?? false;
  const here: Home = { store: useStore(), queries: useQueries(), daemon: useData().daemon };
  return (
    <ReadyContext.Provider value={ready}>
      <OwnJoinedContext.Provider value={ownJoined}>
        <HomeContext.Provider value={here}>
          <JoinedContext.Provider value={joined}>
            {/* Every press says its cluster, this Mac's here and a joined one's in its InCluster (later in the capture), for the modal it opens. */}
            <div className="contents" onPointerDownCapture={() => pressedIn('')} onKeyDownCapture={() => pressedIn('')}>
              {joined.map((j) => (
                <DaemonProvider key={j.id} store={j.store} where={j.daemon}>
                  <DataProvider daemonId={daemonIdOf(j)} client={j.queries} />
                </DaemonProvider>
              ))}
              {ready ? children : null}
            </div>
          </JoinedContext.Provider>
        </HomeContext.Provider>
      </OwnJoinedContext.Provider>
    </ReadyContext.Provider>
  );
}

/** Makes `children` read and write cluster `id` ('' leaves them on this Mac's); a cluster left meanwhile draws nothing. `dim`: its rows
 * fade to 40% while it does not answer. */
export function InCluster({ id, dim, children }: { id: string; dim?: boolean; children: ReactNode }) {
  const j = useJoined().find((c) => c.id === id);
  const at = useCluster();
  const home = useContext(HomeContext);
  if (!id) {
    // Inside a joined cluster's scope, '' reads this Mac's again.
    if (!at || !home) return children;
    return (
      <HereContext.Provider value="">
        <DaemonProvider store={home.store} connect={false}>
          <DataScope daemonId={home.daemon} client={home.queries}>
            {children}
          </DataScope>
        </DaemonProvider>
      </HereContext.Provider>
    );
  }
  if (!j) return null;
  return (
    <HereContext.Provider value={id}>
      <DaemonProvider store={j.store} connect={false}>
        <DataScope daemonId={daemonIdOf(j)} client={j.queries}>
          <div className="contents" onPointerDownCapture={() => pressedIn(id)} onKeyDownCapture={() => pressedIn(id)}>
            {dim ? <Dim cluster={j}>{children}</Dim> : children}
          </div>
        </DataScope>
      </DaemonProvider>
    </HereContext.Provider>
  );
}

/** This cluster's name and machine count, from hello; null before it answers or on a daemon without names. */
export function useClusterName(): { name: string; machines: number } | null {
  const name = useSelected((s) => s.client.hello?.capabilities.cluster?.name ?? null);
  const machines = useSelected((s) => s.client.hello?.capabilities.cluster?.machines ?? 0);
  return name === null ? null : { name, machines };
}

function Dim({ cluster, children }: { cluster: Joined; children: ReactNode }) {
  return useOnline(cluster) ? children : <div className="opacity-40">{children}</div>;
}

/** Whether a joined cluster answers: the shell reaches its master and so does the page. None (this Mac's) always does. */
export function useOnline(j: Joined | undefined): boolean {
  const store = j?.store;
  const subscribe = useCallback((cb: () => void) => store?.subscribe(cb) ?? (() => {}), [store]);
  const down = useSyncExternalStore(subscribe, () => !!store && (store.unreachable || store.conn === 'reconnecting'));
  return !j || (j.reachable && !down);
}

/** An agent's workspace key in the sidebar and the layouts: a joined cluster's agent is `@<cluster>/<agent>`, this Mac's its bare key. */
export const spaceOf = (cluster: string, agent: string) => (cluster ? `@${cluster}/${agent}` : agent);
/** The cluster and the agent a workspace key names. */
export function splitSpace(space: string): { cluster: string; agent: string } {
  const m = /^@(?<cluster>[^/]+)\/(?<agent>.*)$/.exec(space)?.groups;
  return { cluster: m?.cluster ?? '', agent: m?.agent ?? space };
}

export type Of<T> = { cluster: string; data: T };

/** Runs `hook` in this Mac's cluster and in every joined one, and draws `children` with each one's result, this Mac's first, once that
 * one's is in. `sig` picks the part of a result that matters; it is put again only when that part changed by value. */
export function Across<T>({
  hook,
  sig,
  alone,
  children,
}: {
  hook: () => T;
  sig: (t: T) => unknown;
  /** Only the cluster the subtree reads, under ''. */
  alone?: boolean;
  children: (all: Of<T>[]) => ReactNode;
}) {
  const everyone = useJoined();
  const joined = alone ? [] : everyone;
  const [got, setGot] = useState<Record<string, T>>({});
  const put = useCallback((cluster: string, data: T) => setGot((g) => ({ ...g, [cluster]: data })), []);
  // Kept while nothing it is made of changed: a child that hands it up into state must not see a new array every render.
  const ids = ['', ...joined.map((j) => j.id)].join('\n');
  const all = useMemo(() => ids.split('\n').flatMap((c) => (c in got ? [{ cluster: c, data: got[c] }] : [])), [ids, got]);
  return (
    <>
      {alone ? (
        <Probe cluster="" hook={hook} sig={sig} put={put} />
      ) : (
        <InCluster id="">
          <Probe cluster="" hook={hook} sig={sig} put={put} />
        </InCluster>
      )}
      {joined.map((j) => (
        <InCluster key={j.id} id={j.id}>
          <Probe cluster={j.id} hook={hook} sig={sig} put={put} />
        </InCluster>
      ))}
      {'' in got && children(all)}
    </>
  );
}

function Probe<T>({ cluster, hook, sig, put }: { cluster: string; hook: () => T; sig: (t: T) => unknown; put: (c: string, t: T) => void }) {
  const useHook = hook; // a hook name, so it is called as one
  const data = useHook();
  const picked = sig(data);
  const kept = useRef<{ cluster: string; picked: unknown } | null>(null);
  useEffect(() => {
    const was = kept.current;
    const same = was?.cluster === cluster ? replaceEqualDeep(was.picked, picked) : picked;
    if (was && was.cluster === cluster && same === was.picked) return;
    kept.current = { cluster, picked: same };
    put(cluster, data);
  });
  return null;
}

/** A pane's tab as it draws: one another cluster's row opened (`@<cluster>/<kind>`) names its kind, and draws in that cluster. */
export function tabIn<T extends { opens?: string }>(tab: T | undefined): { tab: T | undefined; cluster: string } {
  const { cluster, agent } = splitSpace(tab?.opens ?? '');
  return { tab: tab && cluster ? { ...tab, opens: agent } : tab, cluster };
}

/** A tab's body: its view (persist/tabState) and its cluster. */
export function TabScope({ view, cluster, children }: { view: string | null; cluster: string; children: ReactNode }) {
  return (
    <InCluster id={cluster}>
      <TabId.Provider value={view}>{children}</TabId.Provider>
    </InCluster>
  );
}

/** The cluster of the workspace on screen ('' for this Mac's and the pages'). */
export const SpaceCluster = createContext('');

/** What a control opens, as a tab of the workspace on screen: one of another cluster carries its cluster (`@<cluster>/<kind>`). */
export function useOpensHere<T extends string | null>(opens: T): T {
  // Always, whatever workspace is on screen: that one follows the focused tab, so a tab left bare would read this Mac's board once it
  // has the focus itself.
  const cluster = useCluster();
  return opensIn(cluster, opens);
}
/** `opens` read from `cluster` ('' this Mac): a joined one's carries `@<cluster>/`, once. */
export const opensIn = <T extends string | null>(cluster: string, opens: T): T =>
  (opens && cluster && !splitSpace(opens).cluster ? spaceOf(cluster, opens) : opens) as T;

scopeModals((cluster, node) => <InCluster id={cluster}>{node}</InCluster>);

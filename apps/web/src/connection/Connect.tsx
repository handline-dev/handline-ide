// Opens the daemon: a listener that wants a device token gets the pairing screen until this browser holds one.
import { tokenView } from '@handline/app-core/devices';
import { Store } from '@handline/app-core/shared';
import { shell } from '#src/shell.ts';
import { useShellClusters } from '#src/shell-values.ts';
import { DataProvider, forgetKept, keepData, makeQueryClient, restoreKept } from '@handline/app-data';
import { DaemonProvider } from '@handline/app-react';
import { DaemonClient, masterOf, RECONNECT, webSocketTransport, type Node } from '@handline/client';
import { useCallback, useEffect, useMemo, useState, useSyncExternalStore, type ReactNode } from 'react';
import { browserStorage, daemonUrl } from '#src/connection/daemon.ts';
import { forgetToken, loadToken, needsToken, rememberCluster, tokenRefusal } from '#src/connection/pairing.ts';
import { Pair } from '#src/connection/Pair.tsx';
import { Stopped, useShellDaemon } from '#src/connection/Stopped.tsx';
import { doorUrl, Machines, masterConnect } from '#src/connection/cluster.ts';
import { JoinedClusters } from '#src/connection/clusters.tsx';
import { tellRetries, retryOnWake } from '#src/connection/retryNote.ts';
import { KeepMachines, MasterName } from '#src/connection/master.tsx';

/** A daemon just started answers within a few seconds: nothing is said before this. */
const QUIET_MS = 4000;

/** `on` once it has held for `ms`. */
function useLasting(on: boolean, ms: number): boolean {
  const [held, setHeld] = useState(false);
  useEffect(() => {
    if (!on) return;
    const timer = setTimeout(() => setHeld(true), ms);
    return () => {
      clearTimeout(timer);
      setHeld(false);
    };
  }, [on, ms]);
  return on && held;
}

/** The day of a Unix-seconds time, as "Dec 22"; none for none. */
const dayOf = (at?: number) => (at ? new Date(at * 1000).toLocaleDateString('en-US', { month: 'short', day: 'numeric' }) : undefined);

export function Connect({ children }: { children: ReactNode }) {
  const [storage] = useState(browserStorage);
  // What the desktop shell left for the page (apps/electron preload.ts): this machine's own address, and why its daemon did not start.
  const [{ url, insecure }] = useState(() => daemonUrl(location.search, location, storage?.getItem('shell:own-host') || null));
  const [failure] = useState(() => storage?.getItem('shell:daemon-failure') || null);
  const [token, setToken] = useState(() => (needsToken(url) ? loadToken(storage, url) : null));
  const [lost, setLost] = useState(false);
  // The desktop shell's newer device token: the page connects with it, no reload.
  // In the shell a page without a token waits for the shell's word (a token, or '' for none) on the app's skeleton, not the pairing form.
  const [shellSaidNone, setShellSaidNone] = useState(() => !shell()?.onToken || !storage?.getItem('shell:token-pending'));
  // Why the desktop app could not pair itself: said with Try again, as the desktop app never shows the pairing form.
  const [pairFailure, setPairFailure] = useState(() => storage?.getItem('shell:pair-failure') || null);
  useEffect(
    () =>
      shell()?.onToken?.((t, why) => {
        if (t) return setToken(t);
        setPairFailure(why);
        setShellSaidNone(true);
      }),
    [],
  );
  const [removal, setRemoval] = useState<{ cluster?: string; by?: string; at?: number } | null>(null);
  // The desktop app pairs again; the frame waits meanwhile, and a failure says why.
  const pairAgain = useCallback((was: string | null) => {
    setShellSaidNone(false);
    void shell()
      ?.pairAgain?.(was)
      .then((r) => {
        if (r.ok && r.token) return setToken(r.token);
        setPairFailure(r.ok ? r.failure : r.message);
        setRemoval(r.ok && r.removed ? (r.removal ?? {}) : null);
        setShellSaidNone(true);
      });
  }, []);
  // A revoked device, or a token from an older pairing: the listener refuses it, so it goes; a browser pairs again by hand.
  const refused = useCallback(
    (was: string | null) => {
      forgetToken(storage, url);
      if (storage) forgetKept(storage, url);
      setLost(true);
      setToken(null);
      if (shell()?.pairAgain) pairAgain(was);
    },
    [storage, url, pairAgain],
  );
  useEffect(() => {
    if (!token || !needsToken(url)) return;
    let live = true;
    void tokenRefusal(url, token, webSocketTransport).then((no) => {
      if (!live || !no) return;
      refused(token);
      // A browser board told it was removed says so, once, before it asks to pair again.
      if (no.removed && !shell()) setRemoval({ by: no.by, at: no.at });
    });
    return () => {
      live = false;
    };
  }, [url, token, refused]);
  // The owner's machines: the page joins whichever is master now, with the same token.
  const machines = useMemo(() => new Machines(storage, url), [storage, url]);
  const name = useSyncExternalStore(machines.subscribe, () => machines.get().master?.name ?? '');
  const several = useSyncExternalStore(machines.subscribe, () => (machines.get().machines ?? 1) > 1);
  const master = useMemo(() => ({ name, several }), [name, several]);
  const seen = useCallback(
    (st: { master: { id: string; number: number }; nodes: Node[] }) => {
      machines.seen(st);
      rememberCluster({ store: storage, url, master: st.master.id, doors: machines.get().urls });
      const doors = st.nodes.flatMap((n) => (n.door && doorUrl(n.door) ? [n.door] : []));
      if (doors.length) void shell()?.keepDoors?.(doors);
    },
    [machines, storage, url],
  );
  const shellClusters = useShellClusters();
  useEffect(() => {
    if (shellClusters) machines.relaySaid(shellClusters.find((c) => c.id === '')?.relay);
  }, [machines, shellClusters]);
  const { store, queries } = useMemo(() => {
    const t = token ?? undefined;
    const m = masterConnect({ url, kept: machines.get, open: webSocketTransport, token: t, relay: shell()?.onClusters && machines.relay });
    const client = new DaemonClient({
      client: 'web-pc',
      token: t,
      connect: m.connect,
      reconnect: { ...RECONNECT, tryMs: m.tryMs },
      master: { floor: () => machines.get().master, below: m.below },
    });
    client.onState((st) => {
      if (st === 'closed' && client.refusal?.gate === 'unpaired') refused(token);
      const said = st === 'open' ? masterOf(client.hello) : null;
      if (said) machines.joined(m.at(), said);
    });
    tellRetries(client);
    const s = new Store(client);
    if (insecure) s.fail(`${url} needs wss://`);
    // What the app last read opens it at once, and while the master cannot be reached, instead of an empty frame.
    const qc = makeQueryClient();
    if (storage && !insecure) restoreKept({ kv: storage, daemon: url, store: s, qc });
    return { store: s, queries: qc };
  }, [url, insecure, token, machines, refused, storage]);
  useEffect(() => retryOnWake(store.client), [store]);
  useEffect(() => (storage ? keepData({ kv: storage, daemon: url, store, qc: queries }) : undefined), [storage, url, store, queries]);
  const off = insecure || !!failure;
  const error = useSyncExternalStore(
    (f) => store.subscribe(f),
    () => store.error,
  );
  const unreachable = useSyncExternalStore(
    (f) => store.subscribe(f),
    () => store.unreachable,
  );
  const longGone = useSyncExternalStore(
    (f) => store.subscribe(f),
    () => store.lost,
  );
  const waited = useLasting(unreachable, QUIET_MS);

  const view = tokenView({ needsToken: needsToken(url), token, inShell: !!shell(), shellSaidNone });
  const notApp = off || view === 'failed' || ((!!error || waited) && !store.greeted);
  const daemon = useShellDaemon({ reloadWhenUp: notApp, staleWhenRunning: off && !!failure });
  // The desktop app's daemon is still starting: the frame, with what it does, and never an error.
  const starting = daemon?.state === 'starting' && (
    <AppSkeleton>
      <Stopped text="Starting Handline…" daemon={daemon} waiting />
    </AppSkeleton>
  );
  // In the desktop app a failure sits where the start's spinner was, on the frame.
  const framed = (node: ReactNode) => (daemon ? <AppSkeleton>{node}</AppSkeleton> : node);
  // Refused before it starts: the reason alone, as nothing will be tried.
  if (off) return starting || framed(<Stopped text={error ?? failure ?? ''} daemon={daemon} />);
  if (view === 'wait') return starting || <AppSkeleton />;
  if (view === 'failed')
    return (
      starting ||
      // Try again names no token, so the one refused is tried once more: its cluster may know it again.
      framed(
        <Stopped
          removed={!!removal}
          cluster={removal?.cluster ?? name}
          who={removal?.by}
          when={dayOf(removal?.at)}
          text={`Can't connect to this Mac${pairFailure ? `: ${pairFailure}` : ''}`}
          daemon={daemon}
          onRetry={() => pairAgain(null)}
        />,
      )
    );
  if (view === 'pair' && removal && !shell())
    return (
      <Stopped text="" daemon={null} removed cluster={name} who={removal.by} when={dayOf(removal.at)} onJoin={() => setRemoval(null)} />
    );
  if (view === 'pair') return <Pair url={url} storage={storage} lost={lost} onPaired={setToken} />;
  return (
    // The provider stays while the daemon has not answered yet, so it keeps trying: the frame, with why it waits. A daemon that
    // refuses this client (it is not tried again) gets the reason alone.
    <DaemonProvider store={store} where={url} connect>
      {waited && store.served.size === 0 ? (
        <AppSkeleton>
          <Stopped
            text={
              daemon?.state === 'starting'
                ? 'Starting Handline…'
                : master.several
                  ? `Can't reach the main computer${master.name ? `, ${master.name}` : ''}`
                  : longGone
                    ? "Can't reach Handline"
                    : 'Starting Handline…'
            }
            daemon={daemon}
            waiting
          />
        </AppSkeleton>
      ) : error && !store.greeted && !unreachable ? (
        <Stopped text={error} daemon={daemon} />
      ) : (
        <DataProvider key={`${url} ${token ?? ''}`} daemonId={url} client={queries}>
          <KeepMachines seen={seen} />
          <MasterName.Provider value={master}>
            <JoinedClusters>{children}</JoinedClusters>
          </MasterName.Provider>
        </DataProvider>
      )}
    </DaemonProvider>
  );
}

/** The app's frame drawn empty while the page waits to connect; `children` (why it waits) sits in the main pane. */
function AppSkeleton({ children }: { children?: ReactNode }) {
  const bar = (w: number, h = 'h-3.5') => <div className={`${h} rounded-sm bg-border`} style={{ width: `${w}%` }} />;
  return (
    <div aria-busy aria-label="Loading" className="flex h-full flex-col">
      <div className="flex min-h-0 flex-1">
        <div className="flex w-60 shrink-0 animate-pulse flex-col gap-3 border-r border-border bg-surface px-4 pt-14">
          {[45, 55, 40].map((w, i) => (
            <div key={i}>{bar(w)}</div>
          ))}
          <div className="my-2 h-px bg-border" />
          {[60, 70, 50, 65, 55, 60, 45].map((w, i) => (
            <div key={i} className="flex items-center gap-2">
              <div className="size-3.5 shrink-0 rounded-full bg-border" />
              {bar(w)}
            </div>
          ))}
        </div>
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex h-10 shrink-0 animate-pulse items-center gap-2 border-b border-border px-3">
            <div className="h-6 w-20 rounded-md bg-border" />
            <div className="h-6 w-16 rounded-md bg-border/60" />
          </div>
          <div className="relative flex min-h-0 flex-1 flex-col justify-end gap-4 px-8 pb-6">
            <div className="flex animate-pulse flex-col gap-4">
              <div className="ml-auto h-10 w-1/3 rounded-xl bg-border/60" />
              <div className="flex flex-col gap-2">
                {bar(70)}
                {bar(55)}
              </div>
              <div className="ml-auto h-10 w-1/4 rounded-xl bg-border/60" />
              <div className="h-24 rounded-xl border border-border" />
            </div>
            {children && <div className="absolute inset-x-0 top-1/4 flex justify-center">{children}</div>}
          </div>
        </div>
      </div>
      <div className="h-7 shrink-0 animate-pulse border-t border-border bg-surface" />
    </div>
  );
}

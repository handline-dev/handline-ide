// The data layer's root: the query client, which daemon the keys belong to, and the event bridge that keeps the cache current.
import { createContext, createElement, useContext, useEffect, useState, type ReactNode } from 'react';
import { focusManager, QueryClient, QueryClientProvider, useQueryClient, type Query } from '@tanstack/react-query';
import { useSelected, useStore } from '@handline/app-react';
import type { Topic } from '@handline/client';
import { createBridge, resume, resync } from '#src/bridge.ts';
import { placesHeld } from '#src/chat.ts';
import { retryDelay, retryRead } from '#src/errors.ts';

interface Data {
  daemon: string;
}
const DataContext = createContext<Data | null>(null);

/** `networkMode: 'always'`: the connection is to a daemon, not the internet, and the client waits for `open` and sends a pending call again
 * after a reconnect itself. A write is never retried here; that would double the client's own resend. */
/** A read on screen that failed tries once more when the window is focused again or the daemon connection comes back; a healthy one waits
 *  for events instead. */
export const failedOnly = (q: Query) => q.state.status === 'error';

/** Runs every failed read on screen again, once. */
export const retryFailed = (qc: QueryClient) => qc.refetchQueries({ type: 'active', predicate: failedOnly }, { throwOnError: false });

const retryHere = new Set<() => void>();
/** Hears the moments a failed read tries again (the window focused again, the daemon connection back), for a view whose failed read
 *  is no longer mounted (a suspense boundary's). */
export function onRetryMoment(run: () => void): () => void {
  retryHere.add(run);
  return () => void retryHere.delete(run);
}
const retryMoment = (qc: QueryClient) => {
  void retryFailed(qc);
  for (const run of retryHere) run();
};

export const makeQueryClient = () =>
  new QueryClient({
    defaultOptions: {
      queries: { networkMode: 'always', retry: retryRead, retryDelay, refetchOnWindowFocus: failedOnly, refetchOnReconnect: false },
      mutations: { networkMode: 'always', retry: false },
    },
  });

/** React Query hears only a page becoming visible; a desktop window switched back to stays visible, so its focus counts too. React
 *  Native has a `window` without events. */
function focusOnWindow(): () => void {
  if (typeof window === 'undefined' || !window.addEventListener) return () => {};
  const onFocus = () => focusManager.setFocused(true);
  const onBlur = () => focusManager.setFocused(false);
  window.addEventListener('focus', onFocus);
  window.addEventListener('blur', onBlur);
  return () => {
    window.removeEventListener('focus', onFocus);
    window.removeEventListener('blur', onBlur);
    focusManager.setFocused(undefined);
  };
}

/** Gives the tree React Query, inside a `DaemonProvider`; `daemonId` starts every key so two daemons never share an entry. A gap in
 *  the event stream makes every active query read again; a reconnect replays what was missed (resume); events are cache edits. */
export function DataProvider(props: { daemonId: string; client?: QueryClient; children?: ReactNode }) {
  const { daemonId } = props;
  const store = useStore();
  const [queries] = useState(() => props.client ?? makeQueryClient());
  useEffect(() => {
    const bridge = createBridge(queries, daemonId, {
      me: () => store.me,
      patches: () => store.client.hello?.capabilities.patches === true,
    });
    const offs = [
      store.client.onEvent((e) => bridge.push(e)),
      store.client.onGap(() => resync(queries, daemonId)),
      store.client.onResume((r) => {
        resume(queries, daemonId, { held: placesHeld(queries), replayed: r.replayed });
        retryMoment(queries);
      }),
      focusOnWindow(),
      focusManager.subscribe((focused) => {
        if (focused) for (const run of retryHere) run();
      }),
    ];
    return () => {
      for (const off of offs) off();
      queries.clear();
    };
  }, [store, queries, daemonId]);
  return createElement(
    QueryClientProvider,
    { client: queries },
    createElement(DataContext.Provider, { value: { daemon: daemonId } }, props.children),
  );
}

/** Makes a subtree read and write one daemon whose DataProvider is mounted elsewhere (another cluster's), with its own query client;
 * it sits inside that daemon's store (DaemonProvider with connect off). */
export function DataScope(props: { daemonId: string; client: QueryClient; children?: ReactNode }) {
  return createElement(
    QueryClientProvider,
    { client: props.client },
    createElement(DataContext.Provider, { value: { daemon: props.daemonId } }, props.children),
  );
}

/** The query cache of the daemon this subtree reads, to scope another subtree to it again. */
export const useQueries = () => useQueryClient();

export function useData(): Data {
  const data = useContext(DataContext);
  if (!data) throw new Error('useData needs a DataProvider above it');
  return data;
}

/** Whether a view may read or write `method` now: the connection is open and the daemon lists the method for this caller. */
export function useServes(method: string): { served: boolean; open: boolean } {
  // Until hello has told us what the daemon lists, a view is loading, not "not served".
  const served = useSelected((s) => s.served.size === 0 || s.can(method));
  const open = useSelected((s) => s.conn === 'open');
  return { served, open };
}

/** Streams a topic's events while a view that needs it is mounted (the client keeps a topic once asked for). */
export function useFeed(topic: Topic | undefined, on = true): void {
  const store = useStore();
  useEffect(() => {
    if (topic && on) void store.client.subscribe([topic]).catch(() => {});
  }, [store, topic, on]);
}

// The data layer's root: the query client, which daemon the keys belong to, and the event bridge that keeps the cache current.
import { createElement, useEffect, useState, type ReactNode } from 'react';
import { focusManager, QueryClient, QueryClientProvider, useQueryClient, type Query } from '@tanstack/react-query';
import { useStore } from '@handline/app-react';
import { createBridge, resume, resync } from '#src/bridge.ts';
import { placesHeld } from '#src/chat.ts';
import { DataContext } from '#src/data-context.ts';
import { DirectoryScope } from '#src/read.ts';
import { port } from '#src/port.ts';
import { retryDelay, retryRead } from '#src/errors.ts';
import { drainAttachmentDiscards } from '#src/attachment-drafts/discard.ts';
import { dropCopies } from '#src/offline/chat.ts';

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

/** React Query hears only a page becoming visible; a desktop window switched back to stays visible, so its focus counts too. */
function focusOnFront(): () => void {
  const off = port().onFront((front) => focusManager.setFocused(front));
  return () => {
    off();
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
      drainAttachmentDiscards(store, daemonId),
      store.client.onEvent((e) => bridge.push(e)),
      store.client.onGap(() => {
        bridge.flush(); // what came before the gap lands before the reads it asks for
        resync(queries, daemonId);
      }),
      store.client.onResume((r) => {
        bridge.flush();
        resume(queries, daemonId, { held: placesHeld(queries), replayed: r.replayed });
        retryMoment(queries);
      }),
      store.client.onState((s) => {
        if (s === 'open') dropCopies(queries, daemonId);
      }),
      focusOnFront(),
      focusManager.subscribe((focused) => {
        if (focused) for (const run of retryHere) run();
      }),
    ];
    return () => {
      for (const off of offs) off();
      bridge.dispose();
      queries.clear();
    };
  }, [store, queries, daemonId]);
  return createElement(DataScope, { daemonId, client: queries }, props.children);
}

/** Makes a subtree read and write one daemon whose DataProvider is mounted elsewhere (another cluster's), with its own query client;
 * it sits inside that daemon's store (DaemonProvider with connect off). */
export function DataScope(props: { daemonId: string; client: QueryClient; children?: ReactNode }) {
  const named = createElement(DirectoryScope, null, props.children);
  return createElement(
    QueryClientProvider,
    { client: props.client },
    createElement(DataContext.Provider, { value: { daemon: props.daemonId } }, named),
  );
}

/** The query cache of the daemon this subtree reads, to scope another subtree to it again. */
export const useQueries = () => useQueryClient();

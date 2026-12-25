// Which daemon a subtree reads, and the two things every read asks of the connection. Apart from the provider, which mounts the
// directory scope that reads through them.
import { createContext, useContext, useEffect } from 'react';
import { useSelected, useStore } from '@handline/app-react';
import type { Topic } from '@handline/client';

interface Data {
  daemon: string;
}
export const DataContext = createContext<Data | null>(null);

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

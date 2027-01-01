// The daemon alerts that arrived while the app was open and that the person has not yet acted on or dismissed, by id, oldest first.
import { useEffect } from 'react';
import { useStore } from '@handline/app-react';
import { createStore } from '#src/persist/store.ts';

export const newAlerts = createStore<readonly string[]>([]);

/** Takes an alert's line off the bar; the bell's list keeps it. */
export const putAway = (id: string) => newAlerts.set(newAlerts.get().filter((x) => x !== id));

/** Notes each alert as its for_you event arrives. */
export function useNewAlerts() {
  const { client } = useStore();
  useEffect(
    () =>
      client.onEvent((e) => {
        if (e.type !== 'for_you.opened') return;
        const item = (e.data as { item?: { kind: string; id: string } }).item;
        if (item?.kind !== 'machine') return;
        putAway(item.id);
        newAlerts.set([...newAlerts.get(), item.id]);
      }),
    [client],
  );
}

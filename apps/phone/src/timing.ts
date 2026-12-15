// The trial's measures, drawn on screen so a screenshot reads them: cold start to the list drawn, and back from the background to the
// list read again over an open connection.
import { useEffect, useState } from 'react';
import { AppState } from 'react-native';
import { useSelected, useStore } from '@handline/app-react';
import { Link } from '../modules/handline-link';
import { lastWay } from './link';

type Read = { isSuccess: boolean; isError: boolean; dataUpdatedAt: number };

export function useTimings(drawn: boolean, refetch: () => Promise<Read>): string {
  const store = useStore();
  const [cold, setCold] = useState<number | null>(null);
  const [back, setBack] = useState<string>('–');
  const conn = useSelected((s) => s.conn);
  useEffect(() => {
    if (drawn && cold === null) requestAnimationFrame(() => setCold(Math.round(Link.sinceStart())));
  }, [drawn, cold]);
  useEffect(() => {
    let away = 0;
    const sub = AppState.addEventListener('change', (st) => {
      if (st === 'background') away = Date.now();
      if (st !== 'active') return;
      const t0 = Date.now();
      const gone = away ? Math.round((t0 - away) / 1000) : 0;
      const opened = () =>
        store.conn === 'open'
          ? Promise.resolve()
          : new Promise<void>((done) => {
              const off = store.subscribe(() => {
                if (store.conn === 'open') {
                  off();
                  done();
                }
              });
            });
      // Current only when a read begun after the return succeeded: one sent on the connection that died in the background does not count.
      const current = async () => {
        for (;;) {
          await opened();
          const r = await refetch();
          if (!r.isError && r.isSuccess && r.dataUpdatedAt >= t0 && store.conn === 'open') return;
          await new Promise((next) => setTimeout(next, 10));
        }
      };
      void current().then(() => requestAnimationFrame(() => setBack(`${Date.now() - t0} ms after ${gone} s`)));
    });
    return () => sub.remove();
  }, [store, refetch]);
  return `cold ${cold ?? '…'} ms · back ${back} · ${conn} · ${lastWay} · ${Link.ways()}`;
}

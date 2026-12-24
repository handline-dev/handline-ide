// A phone's view of the owner's agents' pages: it tells the daemon its view and when it was last used (webtab.view), so a page an agent opens
// is laid out at the phone's size while the phone is the device used last, and hears the daemon say such a page was opened (webtab_page).
import { useCallback, useEffect, useRef, useState } from 'react';
import { useStore } from '@handline/app-react';
import { newOperationId } from '#src/send-ops.ts';

export type PhoneView = { width: number; height: number; touch: boolean };
/** A page an agent opened at the phone's size: the agent, and the tab that shows it. */
export type OpenedPage = { agent: string; tab: string };

/** The daemon only needs which device was used last: the use is told at most this often. */
export const USED_MS = 30_000;

/** Tells the daemon `view` while `direct` (webtab.view is refused over the relay) and says the phone is used as `used()` is called, at most
 *  every USED_MS; it stops counting this phone once `direct` ends or the view goes. A new connection tells again: the daemon keeps it by
 *  connection. Returns `used`, for each press or type. */
export function useTellView(view: PhoneView | null, direct: boolean): () => void {
  const { client } = useStore();
  const last = useRef(0);
  const told = useRef<PhoneView | null>(null);
  const active = !!view && direct;
  const { width, height, touch } = view ?? { width: 0, height: 0, touch: false };
  const send = useCallback(
    (v: PhoneView, used?: number) => {
      told.current = v;
      void client.call('webtab.view', { ...v, ...(used ? { used } : {}), request_id: newOperationId() }).catch(() => {});
    },
    [client],
  );
  useEffect(() => {
    if (!active) return;
    const v = { width, height, touch };
    send(v, last.current || undefined);
    const back = client.onResume(() => send(v, last.current || undefined));
    return () => {
      back();
      if (told.current) {
        told.current = null;
        void client.call('webtab.view', { stop: true, request_id: newOperationId() }).catch(() => {});
      }
    };
  }, [client, send, active, width, height, touch]);
  return useCallback(() => {
    const now = Date.now();
    if (!told.current || now - last.current < USED_MS) return;
    last.current = now;
    send(told.current, now);
  }, [send]);
}

/** The latest page the daemon said an agent opened at this phone's size, until `dismiss`. */
export function useOpenedPage(): { page: OpenedPage | null; dismiss: () => void } {
  const { client } = useStore();
  const [page, setPage] = useState<OpenedPage | null>(null);
  useEffect(
    () =>
      client.webTab.add((n) => {
        if (n.kind === 'webtab_page') setPage({ agent: n.agent, tab: n.tab });
      }),
    [client],
  );
  return { page, dismiss: useCallback(() => setPage(null), []) };
}

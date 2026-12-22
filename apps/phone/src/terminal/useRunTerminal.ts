import { useEffect, useState } from 'react';
import { useSelected, useStore } from '@handline/app-react';
import { type TerminalView } from '@handline/client';
import { terminalKey, type RunTerminalInput } from '#src/terminal/keys.ts';

type Snapshot = { rows: ReturnType<TerminalView['lines']>; error?: unknown };
const emptyRows: Snapshot['rows'] = [];

/** Watches a proposal's run. Pass its terminal handle while the view is displayed and read its exit from the proposal feed. */
export function useRunTerminal(handle: string | null | undefined) {
  const { client } = useStore();
  const conn = useSelected((store) => store.conn);
  const [shown, setShown] = useState({ client, handle, snapshot: undefined as Snapshot | undefined });
  const current = shown.client === client && shown.handle === handle;
  if (!current) setShown({ client, handle, snapshot: undefined });

  useEffect(() => {
    if (!handle) return;
    let active = true;
    let offRows: (() => void) | undefined;
    const detach = () => void client.detachTerminalPane(handle).catch(() => {});
    const publish = (snapshot: Snapshot) => setShown({ client, handle, snapshot });
    const attach = () => {
      offState();
      void client.attachTerminalPane(handle).then(
        (view) => {
          if (!active) return detach();
          const read = () => publish({ rows: view.lines() });
          offRows = view.subscribe(read);
          read();
        },
        (error: unknown) => {
          if (active) publish({ rows: emptyRows, error });
        },
      );
    };
    const offState = client.onState((state) => {
      if (state === 'open') attach();
    });
    if (client.state === 'open') attach();
    return () => {
      active = false;
      offState();
      if (offRows) {
        offRows();
        detach();
      }
    };
  }, [client, handle]);

  const snapshot = current ? shown.snapshot : undefined;
  const canSend = !!handle && conn === 'open' && !!snapshot && !('error' in snapshot);
  return {
    rows: snapshot?.rows ?? emptyRows,
    error: snapshot?.error,
    loading: !!handle && !snapshot,
    canSend,
    async send(input: RunTerminalInput) {
      if (!canSend || !handle) throw new Error('Run terminal is unavailable');
      const text = terminalKey(input);
      if (text) await client.sendTerminalInput(handle, text);
    },
  };
}

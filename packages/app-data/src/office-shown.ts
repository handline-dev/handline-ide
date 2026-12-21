// The office this connection's person has open, told to the daemon so the others see where they are (people.list's office).
import { useEffect } from 'react';
import { useStore } from '@handline/app-react';
import type { DaemonClient } from '@handline/client';
import { newOperationId } from '#src/send-ops.ts';

/** How long a workspace stays shown before it is told: passing through several tells only the last. */
const SETTLE_MS = 500;

/** The clients whose connection has told an office. One that has not tells no null: as the newest report it would hide the office the
 *  person has open on another device. */
const told = new WeakSet<DaemonClient>();

/** Tells the daemon the workspace shown, null once it shows none; undefined, while it is not known yet, tells nothing. */
export function useTellOffice(workspace: string | null | undefined): void {
  const { client } = useStore();
  useEffect(() => {
    if (workspace === undefined) return;
    const tell = () => {
      if (workspace === null && !told.has(client)) return;
      told.add(client);
      // A daemon older than the call refuses it, and nothing on screen rests on it.
      void client.call('presence.office', { workspace, request_id: newOperationId() }).catch(() => {});
    };
    const settled = setTimeout(tell, SETTLE_MS);
    // The daemon keeps it by connection: a new one has told nothing yet.
    const back = client.onResume(() => {
      told.delete(client);
      tell();
    });
    return () => {
      clearTimeout(settled);
      back();
    };
  }, [client, workspace]);
}

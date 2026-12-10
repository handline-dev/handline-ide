// The editor's calls for one agent's files: a plain read and write by etag, and the daemon's shared doc (open, push, pull,
// close and its notices), which needs an agent. Each takes the path at call time, so a new file is written where it was just named.
import type { CallParams, DocNotice } from '@handline/client';
import { useStore } from '@handline/app-react';
import { newOperationId } from '#src/send-ops.ts';

/** `agent` null: files by an absolute or ~/ path, read and written plainly. */
export function useDocCalls(agent: string | null) {
  const { client } = useStore();
  const at = (path: string) => ({ path, ...(agent && { agent }) });
  const doc = (path: string) => ({ path, agent: agent ?? '' });
  return {
    read: (path: string) => client.call('file.read', at(path)),
    write: (path: string, text: string, etag: string) =>
      client.call('file.write', { ...at(path), text, etag, request_id: newOperationId() }),
    open: (path: string) => client.call('doc.open', doc(path)),
    push: async (path: string, push: Omit<CallParams<'doc.push'>, 'agent' | 'path' | 'request_id'>) =>
      (await client.call('doc.push', { ...push, ...doc(path), request_id: newOperationId() })).version,
    pull: (path: string, id: string, version: number) => client.call('doc.pull', { ...doc(path), doc: id, version }),
    close: (path: string) => void client.call('doc.close', doc(path)).catch(() => {}),
    /** The doc notices for this agent's file at `path()`, read when each one comes. */
    listen: (path: () => string, f: (n: DocNotice) => void) =>
      client.onDoc((n) => {
        if (n.agent === agent && n.path === path()) f(n);
      }),
  };
}

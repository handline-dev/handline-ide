import { webOf } from '#src/layout/kinds.tsx';
import type { Open } from '#src/layout/openTab.tsx';
import type { RecordedServer } from '#src/layout/webFrom.ts';
import { opensIn } from '#src/connection/clusters.tsx';
import { shell } from '#src/shell.ts';

/** Opens the selected running.list listener through its recorded node. */
export function openRecordedServer(open: Open, cluster: string, server: RecordedServer): boolean {
  if (!shell()?.webPaint || !shell()?.webRoute) return false;
  const url = webOf(`http://localhost:${server.port}/`);
  open(opensIn(cluster, url), 'tab', { from: null, running: server });
  return true;
}

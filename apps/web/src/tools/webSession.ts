// The session a web tab's page loads in: its machine's for a loopback address, readied by the shell (webRoute), else this Mac's own.
import { isLoopbackUrl } from '@handline/client';
import { useEffect, useState, useSyncExternalStore } from 'react';
import { listeners } from '#src/persist/store.ts';
import { shell } from '#src/shell.ts';
import { webTitles } from '#src/tools/webTitles.ts';
import type { RecordedServer } from '#src/layout/webFrom.ts';

/** The machine a tab's localhost is on: its cluster's real id and its node id. */
export type On = { cluster: string; node: string; running?: RecordedServer };
/** How long a localhost page waits for its machine before its tab says it did not load. */
const KNOWN_MS = 5000;
const OWN_SESSION = 'persist:preview';
/** The tabs whose page loads in another machine's session. */
const remote = new Set<string>();
const remoteSubs = listeners();
export const setRemote = (tab: string, { remote: on }: { remote: boolean }) => {
  if (remote.has(tab) === on) return;
  if (on) remote.add(tab);
  else remote.delete(tab);
  remoteSubs.emit();
};
/** Whether the tab's page comes from another machine. */
export const useWebRemote = (tab: string) => useSyncExternalStore(remoteSubs.subscribe, () => remote.has(tab));

/** The session the page loads in: its machine's when its address is a loopback one as it loads, else this Mac's; null while the
 * shell readies it, or while its machine is not known (`on` undefined). */
export function usePartition(tab: string, on: On | null | undefined, url: string): string | null {
  const want = shell()?.webPaint && on && isLoopbackUrl(url) ? on : null;
  const key = want ? JSON.stringify(want) : '';
  const [got, setGot] = useState<{ key: string; partition: string } | null>(null);
  useEffect(() => {
    if (!want) return;
    let live = true;
    const route = shell()?.webRoute?.(want) ?? Promise.resolve(null);
    void route
      .catch(() => null)
      .then((r) => {
        if (!live) return;
        if (r?.ok) return setGot({ key, partition: r.partition });
        // Never this Mac's localhost in its place: the tab says its machine could not be reached.
        setRemote(tab, { remote: true });
        webTitles.failed(tab, { url, code: -130, text: 'ERR_PROXY_CONNECTION_FAILED' });
      });
    return () => void (live = false);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- `key` names `want`
  }, [key]);
  const unknown = on === undefined && !!shell()?.webPaint && isLoopbackUrl(url);
  useEffect(() => {
    if (!unknown) return;
    const late = setTimeout(() => webTitles.failed(tab, { url, code: -118, text: 'ERR_CONNECTION_TIMED_OUT' }), KNOWN_MS);
    return () => clearTimeout(late);
  }, [tab, url, unknown]);
  const partition = unknown ? null : !key ? OWN_SESSION : got?.key === key ? got.partition : null;
  useEffect(() => {
    if (!partition) return;
    setRemote(tab, { remote: partition !== OWN_SESSION });
    return () => setRemote(tab, { remote: false });
  }, [tab, partition]);
  return partition;
}

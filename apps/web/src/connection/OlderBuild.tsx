// A button that cannot work because the app and a Mac run different Handline builds: one toast names the older side, with Update.
import { olderWhere, onOlder, setAppBuild, updateMaster } from '@handline/app-data';
import type { DaemonClient } from '@handline/client';
import { ArrowUp } from 'lucide-react';
import { useEffect } from 'react';
import { shell } from '#src/shell.ts';
import { toast } from '#src/ui/toast.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';

export async function sayOlder({ side, client, what }: { side: 'daemon' | 'app'; client: DaemonClient; what: string }) {
  const { name, master } = await olderWhere(client);
  const why = side === 'daemon' ? `${name} runs an older Handline` : `this app is older than ${name}`;
  const line = `Couldn't ${what.charAt(0).toLowerCase()}${what.slice(1)}: ${why}`;
  const update = () =>
    void updateMaster(client, master!).then(
      () => toast(`Updating ${name}`),
      (e: unknown) => toastFailed(`Couldn't update ${name}`, e),
    );
  toast(line, { tone: 'warning', ms: 12_000, action: master ? { label: 'Update', icon: <ArrowUp />, run: update } : undefined });
}

/** Learns the app's own build once and says each older-build failure the write layer finds. */
export function OlderBuild() {
  useEffect(() => {
    const s = shell();
    void Promise.all([s?.build?.().catch(() => null), s?.updateChannel?.().catch(() => null)]).then(([b, c]) =>
      setAppBuild({ sha: b?.ok ? b.sha : null, version: c?.ok ? c.version : null }),
    );
    return onOlder((t) => void sayOlder(t));
  }, []);
  return null;
}

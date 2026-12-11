// What a Web tab shows where its page did not load, in place of the webview's blank page.
import { useEffect, useState } from 'react';
import { RotateCw } from 'lucide-react';
import { shell } from '#src/shell.ts';
import { Button } from '#src/ui/Button.tsx';
import { SameNetworkOnly } from '#src/tools/SameNetworkOnly.tsx';
import { failWords, overHttp } from '#src/tools/webAddress.ts';
import type { Failed } from '#src/tools/webTitles.ts';
import type { Machine } from '#src/tools/webMachine.ts';

export function WebFailed({
  failed,
  machine,
  loading,
  onLoad,
}: {
  failed: Failed;
  /** The machine the page came from, when it is not this Mac. */
  machine: Machine | null;
  loading: boolean;
  onLoad: (url: string) => void;
}) {
  const sameNetworkOnly = useSameNetworkOnly(failed, machine);
  const { title, why } = failWords(failed, machine);
  const http = overHttp(failed.url);
  return (
    <div role="alert" className="flex h-full flex-col items-center justify-center gap-2 p-6 text-center">
      {sameNetworkOnly ? (
        <SameNetworkOnly />
      ) : (
        <>
          <p className="text-base font-medium text-fg">{title}</p>
          <p className="max-w-md text-sm text-muted">{why}</p>
          <p className="font-mono text-xs text-muted">{failed.text}</p>
        </>
      )}
      <div className="mt-2 flex gap-2">
        <Button icon={<RotateCw />} busy={loading} onClick={() => onLoad(failed.url)}>
          Try again
        </Button>
        {http && (
          <Button variant="ghost" disabled={loading} onClick={() => onLoad(http)}>
            Open over http
          </Button>
        )}
      </div>
    </div>
  );
}

/** Whether the load failed because its machine is reached over the relay only, which no web page crosses, as the shell knows it. */
function useSameNetworkOnly(failed: Failed, machine: Machine | null): boolean {
  const [refused, setRefused] = useState<Failed | null>(null);
  const cluster = machine?.cluster;
  const node = machine?.node;
  useEffect(() => {
    if (cluster === undefined || node === undefined) return;
    let live = true;
    void shell()
      ?.webRoute?.({ cluster, node })
      .then((r) => live && r.ok && r.sameNetworkOnly && setRefused(failed))
      .catch(() => undefined); // the general words stay
    return () => void (live = false);
  }, [failed, cluster, node]);
  return refused === failed;
}

// What a Web tab shows where its page did not load, in place of the webview's blank page.
import { RotateCw } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';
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
  const { title, why } = failWords(failed, machine);
  const http = overHttp(failed.url);
  return (
    <div role="alert" className="flex h-full flex-col items-center justify-center gap-2 p-6 text-center">
      <p className="text-base font-medium text-fg">{title}</p>
      <p className="max-w-md text-sm text-muted">{why}</p>
      <p className="font-mono text-xs text-muted">{failed.text}</p>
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

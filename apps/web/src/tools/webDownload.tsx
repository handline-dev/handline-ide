// The notice of a person's download in a web tab: what came of it, and on the Mac app a way to the file.
import type { ShellWebTabNotice } from '@handline/app-core/shared';
import { ArrowDownToLine, FolderOpen } from 'lucide-react';
import { shell } from '#src/shell.ts';
import { toast } from '#src/ui/toast.tsx';

const MAX = 40;

/** A long file name cut in its middle, so its end and extension stay: "developerID_appl…ion (1).cer". */
export function middle(name: string, max = MAX): string {
  if (name.length <= max) return name;
  const tail = Math.ceil((max - 1) / 2);
  return `${name.slice(0, max - 1 - tail)}…${name.slice(-tail)}`;
}

export function downloaded({ name, ok }: Extract<ShellWebTabNotice, { kind: 'webtab_download' }>) {
  const shown = middle(name);
  if (!ok) return toast(`Download failed: ${shown}`, { tone: 'warning' });
  const show = shell()?.webDownloadShow;
  const gone = () => toast(`Not in Downloads: ${shown}`, { tone: 'warning' });
  const run = () =>
    void show?.(name).then((r) => {
      if (!r.ok) gone();
    }, gone);
  toast(`Downloaded ${shown}`, {
    icon: <ArrowDownToLine size={16} />,
    ...(show && { ms: 8000, action: { label: 'Show in Finder', icon: <FolderOpen />, run } }),
  });
}

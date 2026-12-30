// The tasks and chats on one machine only, as an owner's row in the bell: it stands until another device keeps a copy.
import { useHello } from '@handline/app-react';
import { TriangleAlert } from 'lucide-react';
import { lacksCopy, useDataStatus } from '#src/settings/data/dataStatus.ts';
import { openSettings } from '#src/settings/open.ts';
import { Button } from '#src/ui/Button.tsx';

export function useNoCopy(): boolean {
  const owner = useHello()?.role === 'owner';
  const { status } = useDataStatus();
  return owner && !!status && lacksCopy(status);
}

export function NoCopyRow({ onOpened }: { onOpened: () => void }) {
  const open = () => {
    onOpened();
    openSettings({ section: 'data' });
  };
  return (
    <div className="flex items-center gap-2.5 px-2 py-1.5">
      <TriangleAlert size={16} aria-hidden className="shrink-0 text-warning-text" />
      <span className="min-w-0 flex-1 text-fg">{'Tasks and chats have no copy' /* copy-ok: the owner-approved alert */}</span>
      <Button size="sm" onClick={open}>
        Open Data
      </Button>
    </div>
  );
}

// The tasks and chats on one machine only, as an owner's row in the bell: it stands until another device keeps a copy.
import { useHello } from '@handline/app-react';
import { TriangleAlert, X } from 'lucide-react';
import { useEffect } from 'react';
import { dismissNoCopy, setDismissed, useDismissed } from '#src/requests/dismissed.ts';
import { hasCopy, lacksCopy, useDataStatus } from '#src/settings/data/dataStatus.ts';
import { openSettings } from '#src/settings/open.ts';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';

export function useNoCopy(): boolean {
  const owner = useHello()?.role === 'owner';
  const { status } = useDataStatus();
  const { noCopy: dismissed } = useDismissed();
  const over = dismissed && !!status && hasCopy(status);
  useEffect(() => {
    if (over) setDismissed({ noCopy: false });
  }, [over]);
  return owner && !!status && lacksCopy(status) && !dismissed;
}

export function NoCopyRow({ onOpened }: { onOpened: () => void }) {
  const open = () => {
    onOpened();
    openSettings({ section: 'data' });
  };
  return (
    <div className="flex items-center gap-2.5 py-1.5 pr-1.5 pl-2">
      <TriangleAlert size={16} aria-hidden className="shrink-0 text-warning-text" />
      <span className="min-w-0 flex-1 text-fg">{'Tasks and chats have no copy' /* copy-ok: the owner-approved alert */}</span>
      <span className="flex shrink-0 items-center gap-1">
        <Button size="sm" onClick={open}>
          Open Data
        </Button>
        <IconButton label="Dismiss" onClick={dismissNoCopy}>
          <X size={14} />
        </IconButton>
      </span>
    </div>
  );
}

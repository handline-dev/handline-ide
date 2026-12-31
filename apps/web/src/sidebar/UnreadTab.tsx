// The Unread tab, also a page of the founder's desk in the town: who wrote to the founder unread, each opening its chat, and Mark all read.
import { unreadCount } from '@handline/app-core/shared';
import { useAgents, useWrite } from '@handline/app-data';
import { CheckCheck } from 'lucide-react';
import { useState } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { UnreadRows } from '#src/sidebar/Unread.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Page } from '#src/ui/Page.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';

export function UnreadTab() {
  const unread = unreadCount(useAgents().data?.agents ?? []);
  const seen = useWrite('chat.seen_all');
  const lost = useLost();
  // A row's own click (useOpenable in Row) calls this as its plain open: the chat in this tab's pane.
  // eslint-disable-next-line no-restricted-syntax
  const open = useOpenTab();
  // Read rows stay listed until all are marked read, which lists afresh.
  const [round, setRound] = useState(0);
  const readAll = () => seen.mutate({}, { onSuccess: () => setRound((r) => r + 1) });
  return (
    <ScrollFade keep="unread" className="min-h-0 flex-1">
      <Page className="flex flex-col gap-2 py-3">
        <div className="flex justify-end">
          <Button size="sm" variant="ghost" icon={<CheckCheck size={14} />} disabled={!unread || lost} onClick={readAll}>
            Mark all read
          </Button>
        </div>
        <UnreadRows key={round} onSelect={(key) => open(chatOf(key))} />
      </Page>
    </ScrollFade>
  );
}

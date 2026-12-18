// The app's one way to a chat message from outside its chat: a search hit and a schedule's last run both open this tab. It draws
// chat.locate's window (the whole parts of the chat around the message, as many as the daemon gives) as the chat draws them, so the message
// shows however far back it is, with no paging to it. It is a still window on the past, not the live chat: Open chat goes there.
import { saidNo, useFeed, useNameOf, useRead, why, useChatRows } from '@handline/app-data';
import type { Methods } from '@handline/client';
import { MessageSquare } from 'lucide-react';
import { useEffect, useRef, type ReactNode } from 'react';
import { ChatSkeleton } from '#src/chat/ChatSkeleton.tsx';
import { ChatRows } from '#src/chat/Rows.tsx';
import { clockTime, day } from '@handline/app-core/shared';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Button } from '#src/ui/Button.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { Page } from '#src/ui/Page.tsx';

type Located = Methods['chat.locate']['result'];

export function LocatedTab({ request }: { request: number }) {
  // Its task cards follow task.changed.
  useFeed('tasks');
  // The daemon names the chat that lists the message and reads its window there.
  const found = useRead('chat.locate', { request });
  // A window already drawn stays when reading it again fails: only a first read that fails says so.
  if (found.isError && !found.data && !saidNo(found))
    return (
      <Frame>
        <LoadFailed what="Chat" retry={found.refetch} error={found.error} busy={found.isFetching} layout="page" className="mx-auto" />
      </Frame>
    );
  if (found.isError && !found.data)
    return (
      <Frame>
        <p className="text-sm text-muted">{why(found.error) || 'No longer in a chat'}</p>
      </Frame>
    );
  if (!found.data)
    return (
      <Frame>
        <ChatSkeleton />
      </Frame>
    );
  return <Window key={found.data.agent} at={found.data} request={request} />;
}

function Frame({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto py-4">
      <Page>{children}</Page>
    </div>
  );
}

/** When the window's oldest line was said. */
const oldestOf = (at: Located) => [...at.messages, ...at.transcript].reduce((oldest, l) => (l.at < oldest ? l.at : oldest), at.message.at);

function Window({ at, request }: { at: Located; request: number }) {
  const nameOf = useNameOf();
  const open = useOpenable(chatOf(at.agent));
  const lines = useChatRows(
    { messages: at.messages, items: at.transcript, tasks: at.tasks, from: at.more_older ? oldestOf(at) : null, older: at.more_older },
    at.agent,
  );
  const box = useRef<HTMLDivElement>(null);
  const agent = at.agent;
  // The message comes to the middle and is lit once, as a line that just changed is (styles.css just-changed): once for the message
  // in this chat, as the window is first drawn. The window read again (a recent message's window grows) leaves the reader where they
  // are, so the effect follows which message and whose chat, never the data it was drawn from.
  useEffect(() => {
    const el = box.current?.querySelector(`[data-id="message:${request}"]`);
    if (!el) return;
    el.scrollIntoView({ block: 'center' });
    el.classList.add('rounded-md', 'just-changed');
    const t = setTimeout(() => el.classList.remove('rounded-md', 'just-changed'), 2500);
    return () => clearTimeout(t);
  }, [request, agent]);
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <div className="border-b border-border py-2">
        <Page className="flex items-center gap-2 text-sm">
          <span className="grid size-4 shrink-0 place-items-center text-muted">
            <MessageSquare size={14} />
          </span>
          {/* Each is cut on its own where the bar runs out, so neither runs under the button. */}
          <span className="min-w-0 truncate font-medium text-fg">{nameOf(at.agent)} chat</span>
          <span className="min-w-0 flex-1 truncate text-muted">
            · around {day(at.message.at)}, {clockTime(at.message.at)}
          </span>
          <Button {...open}>Open chat</Button>
        </Page>
      </div>
      <div ref={box} className="min-h-0 flex-1 overflow-y-auto">
        <Page className="flex flex-col py-4">
          {at.more_older && <Edge>Earlier messages in chat</Edge>}
          <ChatRows lines={lines} agent={at.agent} />
          {at.more_newer && <Edge>Later messages in chat</Edge>}
        </Page>
      </div>
    </div>
  );
}

function Edge({ children }: { children: ReactNode }) {
  return <p className="py-3 text-center text-xs text-muted">{children}</p>;
}

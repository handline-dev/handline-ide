// A new lead's empty chat: the folder's most recent Claude Code and Codex chats, one press to hand one over; More… opens the whole list.
import { useDirectory, useFolderChats, useNameOf, useWrite, why } from '@handline/app-data';
import { agoOrDate } from '@handline/app-core/shared';
import { ArrowRight, CircleAlert, History, RotateCw } from 'lucide-react';
import { useState } from 'react';
import { baseName } from '#src/format/path.ts';
import { Input } from '#src/ui/Field.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { ChoiceCard } from '#src/chat/ChoiceCard.tsx';
import { NoteLine } from '#src/chat/NoteLine.tsx';
import { Button } from '#src/ui/Button.tsx';

const SHOWN = 3;

const when = (at: string) => {
  const span = agoOrDate(at);
  return span === 'now' ? span : `${span} ago`;
};

type Chat = NonNullable<ReturnType<typeof useFolderChats>['data']>['chats'][number];

function ChatRow({ chat, onPick }: { chat: Chat; onPick: (chat: Chat) => void }) {
  return (
    <button
      type="button"
      onClick={() => onPick(chat)}
      className="flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-sm outline-none hover:bg-hover focus-visible:bg-hover"
    >
      <ToolLogo tool={chat.tool} size={14} />
      <span className="min-w-0 flex-1 truncate text-fg">{chat.title}</span>
      <span className="shrink-0 text-xs text-muted">
        {when(chat.last)} · {chat.messages} turns
      </span>
      {chat.branch && <span className="max-w-28 shrink-0 truncate font-mono text-xs text-muted">{chat.branch}</span>}
    </button>
  );
}

function Picker({
  chats,
  folder,
  agent,
  pick,
  close,
}: {
  chats: Chat[];
  folder: string;
  agent: string;
  pick: (c: Chat) => void;
  close: () => void;
}) {
  const [words, setWords] = useState('');
  const choose = (chat: Chat) => {
    close();
    pick(chat);
  };
  const shown = chats.filter((c) => c.title.toLowerCase().includes(words.trim().toLowerCase()));
  return (
    <ModalFrame title={`Continue a chat in ${folder}`} description={`${agent} takes it over`} size="lg" onClose={close}>
      {/* eslint-disable-next-line kept/use-kept -- a search in a modal that closes on a pick keeps nothing worth restoring */}
      <Input autoFocus aria-label="Search chats" placeholder="Search" value={words} onChange={(e) => setWords(e.target.value)} />
      <div className="mt-2 flex max-h-80 flex-col overflow-y-auto">
        {shown.map((c) => (
          <ChatRow key={c.id} chat={c} onPick={choose} />
        ))}
      </div>
    </ModalFrame>
  );
}

/** Nothing when the lead's folder has no recent chat. */
export function ContinueChat({ agent, card = false }: { agent: string; card?: boolean }) {
  const d = useDirectory();
  const nameOf = useNameOf();
  const ws = d.workspaces.find((w) => w.key === d.agents.find((a) => a.key === agent)?.workspace);
  const folder = ws?.lead === agent ? (ws.folder ?? '') : '';
  const read = useFolderChats(folder);
  const take = useWrite('chats.continue', agent);
  const [taken, setTaken] = useState(false);
  const [failed, setFailed] = useState<{ chat: Chat; reason: string; at: string } | null>(null);
  const chats = read.data?.chats ?? [];
  if (taken || !chats.length) return null;
  const pick = (chat: Chat) => {
    setTaken(true);
    setFailed(null);
    take.mutate(
      { agent, chat: chat.id },
      {
        onError: (e) => {
          setTaken(false);
          setFailed({ chat, reason: why(e), at: new Date().toISOString() });
        },
      },
    );
  };
  const line = failed && (
    <NoteLine
      mark={<CircleAlert size={14} aria-hidden className="text-danger" />}
      title="Didn't take over"
      words={failed.reason}
      time={agoOrDate(failed.at)}
      action={
        <Button size="sm" variant="ghost" icon={<RotateCw size={12} />} onClick={() => pick(failed.chat)}>
          Try again
        </Button>
      }
    />
  );
  const more = () =>
    void openModal((close) => (
      <Picker chats={chats} folder={baseName(folder)} agent={nameOf(agent)} pick={pick} close={() => close(undefined)} />
    ));
  if (card)
    return (
      <>
        {line}
        <ChoiceCard
          icon={History}
          name="Continue a chat"
          line={`${chats.length} recent ${chats.length === 1 ? 'chat' : 'chats'} in this folder`}
          onClick={more}
        />
      </>
    );
  return (
    <section aria-label="Continue a chat" className="mt-4 flex w-full max-w-lg flex-col gap-1">
      {line}
      <div className="flex items-center px-2 text-xs text-muted">
        <span className="flex-1 text-left">Continue a chat</span>
        <button type="button" onClick={more} className="flex items-center gap-1 hover:text-fg">
          More…
          <ArrowRight size={12} />
        </button>
      </div>
      {chats.slice(0, SHOWN).map((c) => (
        <ChatRow key={c.id} chat={c} onPick={pick} />
      ))}
    </section>
  );
}

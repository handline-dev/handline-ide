// Carry on from Claude Code: the chats the person already has in a folder, the newest ticked, and whether the lead alone or a lead and a
// team picks them up. A folder with none to carry is passed over at once (onSkip), so the screen is only ever seen with a choice in it.
import { useRepoChats } from '@handline/app-data';
import { ArrowLeft, User, Users } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { StepPart } from '#src/ui/StepModal.tsx';

/** The carry workspace.create takes. */
export type Carry = { chats: string[]; team: boolean };

/** `Nov 17`: the month and the day a chat was last worked on. */
const dayOf = (at: string) => new Date(at).toLocaleDateString('en-US', { month: 'short', day: 'numeric' });

type Props = {
  /** The folder's path, and the name it is shown by. */
  path: string;
  name: string;
  onBack?: () => void;
  /** In a stepped modal: its header and Back, its footer holds the buttons. */
  inWindow?: boolean;
  /** The folder has no chat to carry. */
  onSkip: () => void;
  /** `carry` null: start without chats. */
  onGo: (carry: Carry | null) => void;
  /** The start is under way; `team` says which button was pressed. */
  busy: boolean;
};

export function CarryStep({ path, name, onBack, inWindow = false, onSkip, onGo, busy }: Props) {
  const read = useRepoChats(path);
  const chats = read.data?.chats ?? [];
  const newest = chats.find((c) => c.carry)?.id;
  const [ticked, setTicked] = useState<Set<string> | null>(null);
  const [team, setTeam] = useState<boolean | null>(null);
  const settled = !read.isPending; // an error settles it too: no chats
  const none = settled && !newest;
  const skipped = useRef(false);
  useEffect(() => {
    if (!none || skipped.current) return;
    skipped.current = true;
    onSkip();
  });
  if (!settled || none) {
    const wait = (
      <div className="flex justify-center py-8">
        <Spinner size={16} className="text-muted" label="Reading chats" />
      </div>
    );
    return inWindow ? <StepPart footer={onBack && <Button onClick={onBack}>Back</Button>}>{wait}</StepPart> : wait;
  }
  const on = ticked ?? new Set(newest ? [newest] : []);
  const toggle = (id: string) => {
    const next = new Set(on);
    if (!next.delete(id)) next.add(id);
    setTicked(next);
  };
  const go = (withTeam: boolean) => {
    setTeam(withTeam);
    onGo({ chats: chats.filter((c) => on.has(c.id)).map((c) => c.id), team: withTeam });
  };
  const list = (
    <div className="flex flex-col border-y border-border">
      {chats.map((c, i) => (
        <label
          key={c.id}
          className={`flex min-h-14 items-center gap-3 px-2 py-2 ${i ? 'border-t border-border' : ''} ${c.carry ? 'cursor-pointer' : 'cursor-not-allowed text-muted opacity-60'}`}
        >
          <input type="checkbox" checked={on.has(c.id)} disabled={!c.carry || busy} onChange={() => toggle(c.id)} />
          <span className="flex min-w-0 flex-1 flex-col">
            <span className="truncate text-sm text-fg">{c.title ?? 'Untitled chat'}</span>
            {c.branch && <span className="truncate text-xs text-muted">{c.branch}</span>}
          </span>
          <span className="shrink-0 text-xs text-muted">{c.carry ? dayOf(c.last_at) : `${dayOf(c.last_at)} · Too old`}</span>
        </label>
      ))}
    </div>
  );
  if (inWindow)
    return (
      <StepPart
        footer={
          <>
            {onBack && <Button onClick={onBack}>Back</Button>}
            <span className="flex-1" />
            <Button icon={<User />} disabled={!on.size} onClick={() => go(false)}>
              Just a coordinator
            </Button>
            <Button variant="primary" icon={<Users />} disabled={!on.size} onClick={() => go(true)}>
              Coordinator and a team
            </Button>
          </>
        }
      >
        <div className="flex flex-col gap-3">
          {list}
          <button type="button" className="self-center text-sm text-muted hover:text-fg" onClick={() => onGo(null)}>
            Start without chats
          </button>
        </div>
      </StepPart>
    );
  return (
    <div className="m-auto flex w-full max-w-xl flex-col gap-4 overflow-y-auto px-6 py-8">
      {onBack && (
        <Button variant="ghost" icon={<ArrowLeft />} className="self-start" disabled={busy} onClick={onBack}>
          Back
        </Button>
      )}
      <div className="flex flex-col items-center gap-1 text-center">
        <h1 className="font-semibold">Carry on from Claude Code</h1>
        <p className="text-sm text-muted">{name}</p>
      </div>
      {list}
      <div className="grid grid-cols-2 gap-3">
        <Button size="lg" icon={<User />} busy={busy && team === false} disabled={busy || !on.size} onClick={() => go(false)}>
          Just a coordinator
        </Button>
        <Button
          variant="primary"
          size="lg"
          icon={<Users />}
          busy={busy && team === true}
          disabled={busy || !on.size}
          onClick={() => go(true)}
        >
          Coordinator and a team
        </Button>
      </div>
      <button type="button" disabled={busy} className="self-center text-sm text-muted hover:text-fg" onClick={() => onGo(null)}>
        Start without chats
      </button>
    </div>
  );
}

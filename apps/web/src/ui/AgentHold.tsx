// Who uses a tab an agent can hold (Web, Browser, Simulator, Window, Terminal), the one look on each: a turning edge inside the view
// while the agent uses it, still and faint while it idles, none once anyone else has it; and one label at the bottom centre.
import { useNameOf } from '@handline/app-data';
import { Hand, KeyRound, Pause, Undo2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Ago } from '#src/ui/Ago.tsx';
import { Mark } from '#src/ui/Face.tsx';

/** `you`: the person here took it; `person`: someone else has it; `password`: the agent stopped for the person's password. */
export type Holder = { kind: 'agent' | 'you' | 'password' } | { kind: 'person'; name: string };

/** `act`: what the agent does now ("clicking Pay"); `idle`: no act for a while, since `since` when known. */
export function AgentHold({
  agent,
  holder,
  act,
  idle,
  onTake,
  onGiveBack,
}: {
  agent: string;
  holder: Holder | null;
  act?: string;
  idle?: { since?: number } | null;
  onTake?: () => void;
  onGiveBack?: () => void;
}) {
  if (!holder) return null;
  return (
    <div className="pointer-events-none absolute inset-0 z-10">
      {(holder.kind === 'agent' || holder.kind === 'you') && (
        <div aria-hidden className="hold-edge" data-idle={idle ? '' : undefined} data-off={holder.kind === 'you' ? '' : undefined} />
      )}
      <div className="absolute inset-x-0 bottom-2 flex justify-center">
        <Label agent={agent} holder={holder} act={act} idle={idle} onTake={onTake} onGiveBack={onGiveBack} />
      </div>
    </div>
  );
}

function Label({ agent, holder, act, idle, onTake, onGiveBack }: Parameters<typeof AgentHold>[0] & { holder: Holder }) {
  const name = useNameOf()(agent);
  const warn = holder.kind === 'password';
  return (
    <span
      role="status"
      className={`pointer-events-auto flex h-7 items-center gap-1.5 rounded-full border bg-bg pr-1 pl-2 text-xs whitespace-nowrap ${
        warn ? 'border-warning/50' : 'border-border'
      }`}
    >
      {holder.kind === 'agent' && (
        <>
          <Mark who={agent} size={16} />
          <span className="font-medium text-accent">{name}</span>
          <span className="pr-1 text-muted">{idle ? <Idle since={idle.since} /> : act}</span>
        </>
      )}
      {holder.kind === 'you' && (
        <>
          <Hand size={12} aria-hidden />
          <span className="font-medium text-fg">You have it</span>
          <span className="text-muted">{name} waits</span>
        </>
      )}
      {holder.kind === 'password' && (
        <>
          <KeyRound size={12} aria-hidden className="text-warning-text" />
          <span className="font-medium text-warning-text">Your password</span>
          <span className="pr-1.5 text-muted">{name} waits</span>
        </>
      )}
      {holder.kind === 'person' && (
        <>
          <span className="font-medium text-fg">{holder.name}</span>
          <span className="text-muted">using it</span>
        </>
      )}
      {(holder.kind === 'agent' || holder.kind === 'person') && onTake && (
        <button
          type="button"
          onClick={onTake}
          className="flex h-5 items-center gap-1 rounded-full bg-accent px-2 font-medium text-accent-fg hover:opacity-90"
        >
          <Hand size={12} aria-hidden />
          Take over
        </button>
      )}
      {holder.kind === 'you' && onGiveBack && (
        <button type="button" onClick={onGiveBack} className="flex items-center gap-1 rounded-full px-1.5 py-0.5 text-fg hover:bg-hover">
          <Undo2 size={12} aria-hidden />
          Give back
        </button>
      )}
    </span>
  );
}

/** What the label calls the agent's last act; unknown acts read as using it. */
const ACT: Record<string, string> = {
  button: 'pressing a button',
  click: 'clicking',
  download: 'downloading',
  drag: 'dragging',
  hover: 'hovering',
  launch: 'launching',
  open: 'opening',
  press: 'pressing',
  rotate: 'rotating',
  scroll: 'scrolling',
  select: 'selecting',
  swipe: 'swiping',
  tap: 'tapping',
  type: 'typing',
  upload: 'uploading',
};
export const actWord = (act: string | undefined) => (act && ACT[act]) || 'using it';

/** Idle once `ms` passed since the last act at `at` (null: none yet, not idle). */
export function useIdleSince(at: number | null, ms: number): { since: number } | null {
  const [late, setLate] = useState<number | null>(null);
  useEffect(() => {
    if (at === null) return;
    const t = setTimeout(() => setLate(at), Math.max(0, at + ms - Date.now()));
    return () => clearTimeout(t);
  }, [at, ms]);
  return at !== null && late === at ? { since: at } : null;
}

function Idle({ since }: { since?: number }) {
  return since ? (
    <>
      idle <Ago at={new Date(since).toISOString()} />
    </>
  ) : (
    <>idle</>
  );
}

/** How a tab an agent can hold reads in the tab strip: `agent` uses it, `idle` holds it doing nothing, `waits` while the person has it. */
export type TabHoldState = 'agent' | 'idle' | 'waits' | null;

/** The tab's mark: a line in the edge's gradient under it while an agent holds it, a pause while the person has it and the agent waits. */
export function TabHoldMark({ state }: { state: TabHoldState }) {
  if (state === 'waits') return <Pause size={12} className="shrink-0 text-muted" aria-label="Agent waits" />;
  if (!state) return null;
  return (
    <span aria-hidden className={`hold-line absolute inset-x-2 bottom-0 h-0.5 rounded-full ${state === 'idle' ? 'opacity-45' : ''}`} />
  );
}

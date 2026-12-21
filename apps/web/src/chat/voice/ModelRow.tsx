// A choice that runs on a model downloaded to this Mac (the natural voice, the best voice input), drawn like the System voice row: its
// right side says what the download stands at, and its border fills as a ring as it comes.
import { Download, X } from 'lucide-react';
import type { ReactNode } from 'react';
import { BorderRing } from '#src/chat/voice/Ring.tsx';
import type { Natural } from '#src/chat/voice/voice.ts';

export type ModelAct = (what: 'download' | 'cancel' | 'remove') => void;
const MB = (bytes: number) => Math.round(bytes / 1e6);

/** `on`: the choice in use. `mb`: the download's size, shown before it starts. */
export function ModelRow({
  on,
  model: m,
  mb,
  pick,
  act,
  children,
}: {
  on: boolean;
  model: Natural['model'];
  mb: number;
  pick: () => void;
  act: ModelAct;
  children: ReactNode;
}) {
  const coming = m.state === 'downloading';
  const side =
    m.state === 'downloading' ? (
      <>
        {MB(m.got)} of {MB(m.total)} MB
        <button
          type="button"
          aria-label="Stop download"
          onClick={() => act('cancel')}
          className="rounded p-0.5 hover:bg-hover hover:text-fg"
        >
          <X size={12} />
        </button>
      </>
    ) : m.state === 'ready' ? (
      <>
        On this Mac ·
        <button type="button" onClick={() => act('remove')} className="hover:text-fg">
          Remove
        </button>
      </>
    ) : m.state === 'failed' ? (
      <>
        <span className="truncate text-danger">{m.message}</span> ·
        <button type="button" onClick={() => act('download')} className="hover:text-fg">
          Retry
        </button>
      </>
    ) : (
      <>
        <Download size={12} />
        {mb} MB
      </>
    );
  return (
    <div
      className={`relative flex h-8 items-center gap-1.5 rounded-md border px-2.5 ${coming ? 'border-transparent text-fg' : on ? 'border-accent text-accent' : 'border-border text-fg'}`}
    >
      {coming && <BorderRing share={m.total ? m.got / m.total : 0} />}
      <button
        type="button"
        onClick={pick}
        className="flex h-full flex-1 items-center gap-1.5 text-left outline-none after:absolute after:inset-0 after:rounded-md focus-visible:after:ring-2 focus-visible:after:ring-accent"
      >
        {children}
      </button>
      <span className="relative flex min-w-0 items-center gap-1 text-xs text-muted">{side}</span>
    </div>
  );
}

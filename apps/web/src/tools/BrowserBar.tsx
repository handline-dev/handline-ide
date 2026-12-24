// A browser's own bar: Back, Forward, Reload or Stop, the address to type, and a loading line. The Web tab and an agent's browser screen share it.
import { useKept } from '@handline/app-react';
import { ArrowLeft, ArrowRight, RotateCw, X } from 'lucide-react';
import { useState, type ReactNode, type Ref, type SubmitEvent } from 'react';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Input } from '#src/ui/Field.tsx';
import { TYPED } from '#src/ui/windows.ts';
import { addressOf } from '#src/tools/webAddress.ts';

export type BarGo = 'back' | 'forward' | 'reload' | 'stop';

export function BrowserBar({
  at,
  asked,
  title,
  canBack,
  canForward,
  canReload,
  loading,
  onGo,
  onOpen,
  addressRef,
  autoFocus,
  before,
  children,
}: {
  /** Where the page is; the typed address follows it when it moves. */
  at: string;
  /** The address last opened from outside the bar (a server picked): shown at once, before the page reports it. */
  asked?: string;
  title?: string;
  canBack: boolean;
  canForward: boolean;
  canReload: boolean;
  loading: boolean;
  onGo: (go: BarGo) => void;
  onOpen: (url: string) => void;
  addressRef?: Ref<HTMLInputElement>;
  autoFocus?: boolean;
  /** Beside the address, on its left (a server picker). */
  before?: ReactNode;
  /** After the address (the page's own tools). */
  children?: ReactNode;
}) {
  const [typed, setTyped] = useKept('browser:typed', at);
  const [seen, setSeen] = useKept('browser:seen', at);
  const [seenAsked, setSeenAsked] = useState(asked);
  if (at !== seen) {
    setSeen(at);
    if (at) setTyped(at);
  }
  if (asked !== seenAsked) {
    setSeenAsked(asked);
    if (asked) setTyped(asked);
  }
  const submit = (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    const a = addressOf(typed);
    if (!a) return;
    setTyped(a);
    onOpen(a);
  };
  return (
    <form className="@container relative flex h-9 shrink-0 items-center gap-1 border-b border-border px-2" onSubmit={submit}>
      <IconButton label="Back" onClick={() => onGo('back')} disabled={!canBack}>
        <ArrowLeft size={14} />
      </IconButton>
      <IconButton label="Forward" onClick={() => onGo('forward')} disabled={!canForward}>
        <ArrowRight size={14} />
      </IconButton>
      {loading ? (
        <IconButton label="Stop" onClick={() => onGo('stop')}>
          <X size={14} />
        </IconButton>
      ) : (
        <IconButton label="Reload" onClick={() => onGo('reload')} disabled={!canReload}>
          <RotateCw size={14} />
        </IconButton>
      )}
      {before}
      <Input
        ref={addressRef}
        autoFocus={autoFocus}
        {...(autoFocus && { [TYPED]: '' })}
        aria-label="Address"
        title={title}
        className="h-7! min-w-24 flex-1"
        placeholder="localhost:5173 or an address"
        value={typed}
        onChange={(e) => setTyped(e.target.value)}
        onFocus={(e) => e.target.select()}
      />
      {children}
      {loading && (
        <div aria-hidden className="pointer-events-none absolute inset-x-0 -bottom-px h-0.5 overflow-hidden">
          <div className="page-loading h-full w-1/4 bg-accent" />
        </div>
      )}
    </form>
  );
}

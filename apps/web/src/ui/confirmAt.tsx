import { Popover as P } from '@base-ui/react/popover';
import { Check } from 'lucide-react';
import { useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';
import { listeners } from '#src/persist/store.ts';
import { Button, useAction } from '#src/ui/Button.tsx';
import { floatingSurface, PopoverArrow } from '#src/ui/Popover.tsx';
import { dismissesBy, useLayer } from '#src/ui/layers.tsx';
import { modalText } from '#src/ui/modal.tsx';
import { focusBack } from '#src/ui/windows.ts';

type Options = {
  title: ReactNode;
  message?: ReactNode;
  confirmText?: string;
  cancelText?: string;
  /** The opening action's own icon, drawn before the confirm's word. */
  icon?: ReactNode;
  danger?: boolean;
  /** The call the confirm makes: the popover stays, its button turning, until it ends; a refusal keeps it open. */
  run?: () => Promise<unknown>;
  /** Room for a list, each line of it on one line. */
  wide?: boolean;
  /** A second way to say yes, between Cancel and the confirm; it resolves true as the confirm does. */
  also?: { text: string; icon: ReactNode; run: () => Promise<unknown> };
  /** Closes the popover unanswered: what it asked about is gone. */
  signal?: AbortSignal;
};

type Entry = Options & { id: number; anchor: HTMLElement; open: boolean; resolve: (ok: boolean) => void };

let entries: Entry[] = [];
let nextId = 0;
const { emit, subscribe } = listeners();
const set = (next: Entry[]) => {
  entries = next;
  emit();
};

function close(id: number, answer: 'yes' | 'no') {
  const e = entries.find((x) => x.id === id);
  if (!e?.open) return;
  e.resolve(answer === 'yes');
  set(entries.map((x) => (x.id === id ? { ...x, open: false } : x)));
}

/** confirm() as a small popover at the pressed control, for a yes/no with no choice in it. */
export function confirmAt(anchor: HTMLElement, options: Options): Promise<boolean> {
  // A press on the control while its popover is up closes it (an outside press), and its click must not open it again.
  const shown = entries.find((x) => x.anchor === anchor);
  if (shown) {
    close(shown.id, 'no');
    return Promise.resolve(false);
  }
  return new Promise((resolve) => set([...entries, { ...options, id: ++nextId, anchor, open: true, resolve }]));
}

export function ConfirmAtHost() {
  const list = useSyncExternalStore(subscribe, () => entries);
  return list.map((e) => <ConfirmAt key={e.id} entry={e} />);
}

function ConfirmAt({ entry: e }: { entry: Entry }) {
  const call = useAction();
  const second = useAction();
  const busy = call.busy || second.busy;
  const cancel = () => close(e.id, 'no');
  const yes = () => (e.run ? void call.go(e.run).then((ok) => ok && close(e.id, 'yes')) : close(e.id, 'yes'));
  const dismiss = () => !busy && cancel();
  const root = useRef<HTMLDivElement>(null);
  const [back] = useState(focusBack);
  useLayer({ on: e.open, close: dismiss, root });
  useEffect(() => {
    const gone = () => close(e.id, 'no');
    e.signal?.addEventListener('abort', gone);
    return () => e.signal?.removeEventListener('abort', gone);
  }, [e.id, e.signal]);
  useEffect(() => {
    // A primary button keeps its own colour: the wash would pale it under its white word.
    if (!e.open || e.anchor.classList.contains('bg-selected') || e.anchor.classList.contains('bg-accent')) return;
    e.anchor.classList.add('bg-selected');
    return () => e.anchor.classList.remove('bg-selected');
  }, [e.open, e.anchor]);
  const icon = e.icon ?? (e.danger ? undefined : <Check />);
  return (
    <P.Root
      open={e.open}
      onOpenChange={dismissesBy(dismiss)}
      onOpenChangeComplete={(open) => !open && set(entries.filter((x) => x.id !== e.id))}
    >
      <P.Portal>
        <P.Positioner
          anchor={e.anchor}
          side="top"
          align="end"
          sideOffset={10}
          collisionPadding={8}
          // Closing as its control leaves, it would jump to the window's corner: it is not drawn there.
          className={e.open ? 'z-50' : 'z-50 data-[anchor-hidden]:invisible'}
        >
          <P.Popup
            ref={root}
            finalFocus={back}
            className={`${floatingSurface} flex w-max min-w-60 flex-col gap-1 p-3 text-sm ${e.wide ? 'max-w-104' : 'max-w-80'}`}
          >
            <P.Title className="font-semibold">{e.title}</P.Title>
            {e.message && (
              <P.Description render={<div />} className="text-muted">
                {e.message}
              </P.Description>
            )}
            <div className="flex justify-end gap-2 pt-2">
              <Button disabled={busy} onClick={cancel}>
                {e.cancelText ?? modalText.cancel}
              </Button>
              {e.also && (
                <Button
                  icon={e.also.icon}
                  busy={second.busy}
                  disabled={call.busy}
                  onClick={() => void second.go(e.also!.run).then((ok) => ok && close(e.id, 'yes'))}
                >
                  {e.also.text}
                </Button>
              )}
              <Button variant={e.danger ? 'danger' : 'primary'} icon={icon} autoFocus busy={call.busy} disabled={second.busy} onClick={yes}>
                {e.confirmText ?? modalText.ok}
              </Button>
            </div>
            <PopoverArrow />
          </P.Popup>
        </P.Positioner>
      </P.Portal>
    </P.Root>
  );
}

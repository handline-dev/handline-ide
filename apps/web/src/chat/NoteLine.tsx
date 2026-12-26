import { Copy } from 'lucide-react';
import type { ReactNode } from 'react';
import { copy } from '#src/ui/copy.ts';
import { Button } from '#src/ui/Button.tsx';
import { ModalFrame, openModal } from '#src/ui/modal.tsx';

/** A note of the chat that says what happened to the agent itself (a failed start, a long action): its mark, the time after it, the reason
 * under, then the one button that helps with Details beside it, which opens a modal with the raw text. `quiet` turns it grey: a record. */
export function NoteLine({
  mark,
  title,
  words,
  action,
  time,
  details,
  quiet = false,
  oneLine = false,
}: {
  mark: ReactNode;
  title: ReactNode;
  words?: ReactNode;
  action?: ReactNode;
  time?: string;
  /** The modal Details opens: its title, what the daemon printed, and the one thing to do (the line's button in its filled look). */
  details?: { title: string; raw: string; action?: ReactNode } | null;
  quiet?: boolean;
  /** The time and Details follow the title on its own line, with a dot between. */
  oneLine?: boolean;
}) {
  const showDetails = (d: NonNullable<typeof details>) =>
    void openModal((close) => (
      <ModalFrame
        title={d.title}
        onClose={() => close()}
        footer={d.action ? <div onClickCapture={() => close()}>{d.action}</div> : undefined}
      >
        <div className="flex flex-col gap-3 text-sm">
          <div className="flex flex-col gap-0.5">
            {words && <span className="[overflow-wrap:anywhere]">{words}</span>}
            {time && <span className="text-xs text-muted">{time}</span>}
          </div>
          <div className="flex flex-col gap-1">
            <div className="flex items-center justify-between text-xs text-muted">
              What it printed
              <Button size="sm" variant="ghost" icon={<Copy size={12} />} onClick={() => void copy(d.raw, 'the details')}>
                Copy
              </Button>
            </div>
            <pre className="max-h-60 overflow-y-auto rounded-md bg-surface p-2 font-mono text-xs [overflow-wrap:anywhere] whitespace-pre-wrap">
              {d.raw}
            </pre>
          </div>
        </div>
      </ModalFrame>
    ));
  return (
    <div role="status" className={`flex flex-col gap-1 py-2 text-sm ${quiet ? 'text-muted' : ''}`}>
      <div className="flex min-w-0 items-center gap-2">
        <span className="grid size-4 shrink-0 place-items-center">{mark}</span>
        <span className={quiet ? '' : 'font-medium'}>{title}</span>
        {time && <span className="text-xs text-muted">{oneLine ? `· ${time}` : time}</span>}
        {oneLine && details && (
          <>
            <span aria-hidden className="text-xs text-muted">
              ·
            </span>
            <DetailsButton onClick={() => showDetails(details)} />
          </>
        )}
      </div>
      {words && <span className="ml-6 min-w-0 text-muted [overflow-wrap:anywhere]">{words}</span>}
      {(action || (details && !oneLine)) && (
        <div className="ml-6 flex items-center gap-3">
          {action}
          {details && !oneLine && <DetailsButton onClick={() => showDetails(details)} />}
        </div>
      )}
    </div>
  );
}

function DetailsButton({ onClick }: { onClick: () => void }) {
  return (
    <button type="button" onClick={onClick} className="cursor-pointer rounded-sm text-xs text-muted hover:text-fg">
      Details ›
    </button>
  );
}

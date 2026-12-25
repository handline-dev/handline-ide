// A mark that explains itself on click: the mark and its name as a title, a plain line about what it means now, and the one action that helps.
/* eslint-disable keys/own -- Enter on the mark or in its panel must not reach the row, whose Enter opens the chat */
import { ArrowRight, Check } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { useTourMark, type TourKind } from '#src/ui/marksTour.ts';

export type MarkAction = { label: string; icon: ReactNode; primary?: boolean; run: () => void };

/** `mark` is the glyph as drawn; clicking it opens the popover and never the row it sits in, whose click opens the chat. */
export function MarkPopover({
  mark,
  name,
  action,
  children,
  side = 'right',
  tour,
}: {
  mark: ReactNode;
  name: string;
  action?: MarkAction;
  children: ReactNode;
  side?: 'top' | 'right' | 'bottom';
  /** The kind of mark it is in the tour of the marks; none stays out of it. */
  tour?: TourKind;
}) {
  const [open, setOpen] = useState(false);
  const [el, setEl] = useState<HTMLButtonElement | null>(null);
  const step = useTourMark(tour, el);
  useEffect(() => {
    if (step) el?.scrollIntoView({ block: 'nearest' });
  }, [step, el]);
  const run = () => {
    setOpen(false);
    step?.end();
    action?.run();
  };
  const halt = (e: { stopPropagation: () => void }) => e.stopPropagation();
  const stop = { onClick: halt, onAuxClick: halt, onContextMenu: halt, onDragStart: halt };
  const trigger = (
    <button
      type="button"
      ref={setEl}
      aria-label={`${name}: what this means`}
      {...stop}
      onKeyDown={(e) => e.stopPropagation()}
      draggable={false}
      className={`grid h-4 min-w-4 shrink-0 cursor-default place-items-center rounded-sm outline-none focus-visible:ring-1 focus-visible:ring-accent ${step ? 'ring-2 ring-accent' : ''}`}
    >
      {mark}
    </button>
  );
  return (
    <Popover side={side} align="start" open={open || !!step} onOpenChange={(o) => (step ? !o && step.end() : setOpen(o))} trigger={trigger}>
      <div className="flex w-64 flex-col gap-2 text-sm" {...stop} onKeyDown={(e) => e.stopPropagation()}>
        <div className="flex items-center gap-2 font-medium text-fg">
          <span className="flex min-h-4 min-w-4 items-center justify-center">{mark}</span>
          <span className="flex-1">{name}</span>
          {step && <span className="text-xs font-normal text-muted">{`${step.index + 1} of ${step.total}`}</span>}
        </div>
        <div className="text-muted">{children}</div>
        {step ? (
          <>
            {action && (
              <button type="button" onClick={run} className="self-start text-xs text-accent">
                {`${action.label} ›`}
              </button>
            )}
            <div className="flex items-center justify-between pt-1">
              <button type="button" onClick={step.back ?? step.end} className="text-xs text-muted">
                {step.back ? 'Back' : 'Later'}
              </button>
              <Button
                size="sm"
                variant="primary"
                icon={step.index + 1 === step.total ? <Check /> : <ArrowRight />}
                onClick={step.index + 1 === step.total ? step.end : step.next}
              >
                {step.index + 1 === step.total ? 'Done' : 'Next'}
              </Button>
            </div>
          </>
        ) : (
          action && (
            <div className="flex justify-end">
              <Button size="sm" variant={action.primary ? 'primary' : 'secondary'} icon={action.icon} onClick={run}>
                {action.label}
              </Button>
            </div>
          )
        )}
      </div>
    </Popover>
  );
}

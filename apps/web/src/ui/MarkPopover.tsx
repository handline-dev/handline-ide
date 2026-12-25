// A mark that explains itself on click: the mark and its name as a title, a plain line about what it means now, and the one action that helps.
/* eslint-disable keys/own -- Enter on the mark or in its panel must not reach the row, whose Enter opens the chat */
import { useState, type ReactNode } from 'react';
import { Button } from '#src/ui/Button.tsx';
import { Popover } from '#src/ui/Popover.tsx';

export type MarkAction = { label: string; icon: ReactNode; primary?: boolean; run: () => void };

/** `mark` is the glyph as drawn; clicking it opens the popover and never the row it sits in, whose click opens the chat. */
export function MarkPopover({
  mark,
  name,
  action,
  children,
  side = 'right',
}: {
  mark: ReactNode;
  name: string;
  action?: MarkAction;
  children: ReactNode;
  side?: 'top' | 'right' | 'bottom';
}) {
  const [open, setOpen] = useState(false);
  const run = () => {
    setOpen(false);
    action?.run();
  };
  const halt = (e: { stopPropagation: () => void }) => e.stopPropagation();
  const stop = { onClick: halt, onAuxClick: halt, onContextMenu: halt, onDragStart: halt };
  const trigger = (
    <button
      type="button"
      aria-label={`${name}: what this means`}
      {...stop}
      onKeyDown={(e) => e.stopPropagation()}
      draggable={false}
      className="grid h-4 min-w-4 shrink-0 cursor-default place-items-center rounded-sm outline-none focus-visible:ring-1 focus-visible:ring-accent"
    >
      {mark}
    </button>
  );
  return (
    <Popover side={side} align="start" open={open} onOpenChange={setOpen} trigger={trigger}>
      <div className="flex w-64 flex-col gap-2 text-sm" {...stop} onKeyDown={(e) => e.stopPropagation()}>
        <div className="flex items-center gap-2 font-medium text-fg">
          <span className="flex min-h-4 min-w-4 items-center justify-center">{mark}</span>
          {name}
        </div>
        <div className="text-muted">{children}</div>
        {action && (
          <div className="flex justify-end">
            <Button size="sm" variant={action.primary ? 'primary' : 'secondary'} icon={action.icon} onClick={run}>
              {action.label}
            </Button>
          </div>
        )}
      </div>
    </Popover>
  );
}

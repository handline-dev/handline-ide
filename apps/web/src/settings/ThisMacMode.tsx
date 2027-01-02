// How the Mac in front of the person is used, as three radio rows: in the device panel, on its page in Settings, and from what waits on it.
import { MAC_MODES, standbyCountLine, type MacMode } from '#src/settings/modeWords.ts';
import { useRead } from '@handline/app-data';
import { Armchair, Check, Handshake, TriangleAlert, Zap } from 'lucide-react';
import { useRef, useState, type ReactElement } from 'react';
import { usePickMode, useThisMac } from '#src/settings/data/thisMac.ts';
import { Popover } from '#src/ui/Popover.tsx';

const ICON: Record<MacMode, typeof Zap> = { standby: Armchair, together: Handshake, solo: Zap };

/** `page`: as the rows of a Settings card. `anchor`: where the question stands, in place of the pressed row; `done` closes what holds
 *  the rows. */
export function ThisMacMode({ page, anchor, done }: { page?: boolean; anchor?: () => HTMLElement | null; done?: () => void }) {
  const { node, value, solo, noOther } = useThisMac();
  const pick = usePickMode();
  if (!node) return null;
  const press = (mode: MacMode, row: HTMLElement) => {
    const at = anchor?.() ?? row;
    done?.();
    void pick(mode, at);
  };
  return (
    <div role="radiogroup" aria-label="This Mac" className={page ? 'divide-y divide-border' : 'flex flex-col'}>
      {MAC_MODES.map(({ value: mode, word, note }) => {
        const Icon = ICON[mode];
        const chosen = value === mode;
        return (
          <button
            key={mode}
            type="button"
            role="radio"
            aria-checked={chosen}
            onClick={(e) => press(mode, e.currentTarget)}
            className={`flex w-full items-center text-left text-sm text-fg outline-none hover:bg-hover/30 focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-inset ${page ? 'gap-3 px-4 py-2.5' : 'gap-2 rounded-md px-2 py-1'}`}
          >
            <Icon size={16} className={`shrink-0 ${chosen ? 'text-accent' : 'text-muted'}`} />
            <span className="min-w-0 flex-1">
              {word}
              <span className="block text-xs text-muted">{note}</span>
              {mode === 'standby' && chosen && noOther && (
                <span className="flex items-center gap-1 text-xs text-warning-text">
                  <TriangleAlert size={12} aria-hidden />
                  No other device to work
                </span>
              )}
            </span>
            {chosen && <Check size={14} className="shrink-0 text-accent" />}
          </button>
        );
      })}
      {solo && <p className={`text-xs text-muted ${page ? 'px-4 py-2' : 'px-2 py-1'}`}>{solo} is on Solo</p>}
    </div>
  );
}

/** The rows in a popover over `trigger`; the question of a pick stands at it. */
export function ModeMenu({ trigger }: { trigger: ReactElement }) {
  const [open, setOpen] = useState(false);
  const holder = useRef<HTMLSpanElement>(null);
  return (
    <span ref={holder} className="flex min-w-0">
      <Popover side="top" align="end" open={open} onOpenChange={setOpen} trigger={trigger}>
        <div className="w-72">
          <ThisMacMode anchor={() => holder.current?.querySelector('button') ?? null} done={() => setOpen(false)} />
        </div>
      </Popover>
    </span>
  );
}

/** The bottom bar's line for the tasks that wait on this Mac's Standby: one per agent whose hold names it. */
export function StandbyWait() {
  const { node } = useThisMac();
  const agents = useRead('agents.list', {}).data?.agents ?? [];
  const waiting = node ? agents.filter((a) => a.status?.standby?.device === node.id).length : 0;
  if (!waiting) return null;
  const line = standbyCountLine(waiting);
  return (
    <ModeMenu
      trigger={
        <button
          data-reason
          type="button"
          title={line}
          className="flex min-w-3.5 max-w-xs shrink items-center gap-1.5 text-fg hover:underline"
        >
          <TriangleAlert size={14} className="shrink-0 text-warning-text" />
          <span className="truncate">{line}</span>
        </button>
      }
    />
  );
}

// The Tasks list's filter row with New task at its right: every filter as a chip while they fit, else the current one as a chip whose
// menu holds them all.
import { ChevronDown } from 'lucide-react';
import { type ComponentProps, type ReactNode, useRef } from 'react';
import { Menu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import { useSize } from '#src/ui/useSize.ts';

export interface Filter {
  key: string;
  label: string;
  /** The number beside the label; none where it is not read. */
  count?: number;
  on: boolean;
  pick: () => void;
}

/** `extra` turns on and off beside the filters, of which one is on. `action` keeps its words at the right. */
export function TasksFilter({ filters, extra, action }: { filters: Filter[]; extra?: Filter; action: ReactNode }) {
  const row = useRef<HTMLDivElement>(null);
  const all = useRef<HTMLDivElement>(null);
  const end = useRef<HTMLDivElement>(null);
  const width = (el: HTMLDivElement) => el.offsetWidth;
  const rowWidth = useSize(row, width, 0);
  // The whole row's own width, measured also while it is not the one drawn, so nothing flickers at the edge.
  const allWidth = useSize(all, width, 0);
  const endWidth = useSize(end, width, 0);
  const gap = 8;
  const fits = allWidth + gap + endWidth <= rowWidth;
  const current = filters.find((f) => f.on);
  return (
    <div ref={row} className="flex items-center gap-2">
      <div className="relative flex min-w-0 flex-1 items-center overflow-clip">
        <div ref={all} className={`flex w-max shrink-0 items-center gap-2 ${fits ? '' : 'invisible absolute'}`}>
          {[...filters, ...(extra ? [extra] : [])].map((f) => (
            <Chip key={f.key} on={f.on} aria-pressed={f.on} onClick={f.pick}>
              <Words filter={f} />
            </Chip>
          ))}
        </div>
        {!fits && current && (
          <Menu
            trigger={
              <Chip on className="flex min-w-0 items-center gap-1">
                <span className="truncate">
                  <Words filter={current} />
                </span>
                <ChevronDown size={14} className="shrink-0" aria-hidden />
              </Chip>
            }
          >
            {filters.map((f) => (
              <MenuItem key={f.key} checked={f.on} onClick={f.pick}>
                <Words filter={f} />
              </MenuItem>
            ))}
            {extra && (
              <>
                <MenuSeparator />
                <MenuItem checked={extra.on} onClick={extra.pick}>
                  <Words filter={extra} />
                </MenuItem>
              </>
            )}
          </Menu>
        )}
      </div>
      <div ref={end} className="shrink-0">
        {action}
      </div>
    </div>
  );
}

function Words({ filter }: { filter: Filter }) {
  return (
    <>
      {filter.label}
      {filter.count === undefined ? null : <span className="ml-1.5 text-accent tabular-nums">{filter.count}</span>}
    </>
  );
}

function Chip({ on, className = '', ...button }: ComponentProps<'button'> & { on: boolean }) {
  return (
    <button
      type="button"
      {...button}
      className={`h-7 shrink-0 whitespace-nowrap rounded-md px-2.5 text-sm ${on ? 'bg-selected text-fg' : 'text-muted hover:bg-hover/30'} ${className}`}
    />
  );
}

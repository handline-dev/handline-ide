// A dropdown the page opened (<select>): the shell's frames carry no popup, so the app draws the page's choices as its own menu at the
// dropdown's box, and the page gets the one picked, as a browser's own menu gives it.
import { Menu as M } from '@base-ui/react/menu';
import type { RefObject } from 'react';
import { useRef, useSyncExternalStore } from 'react';
import { MenuItem, MenuLabel } from '#src/ui/Menu.tsx';
import { floatingSurface } from '#src/ui/Popover.tsx';
import { paintAct, paintSelect, subscribePaint } from '#src/tools/webPaint.ts';
import { seenCanvas } from '#src/tools/webPlace.ts';

export function WebSelect({ tab, canvas }: { tab: string; canvas: RefObject<HTMLCanvasElement | null> }) {
  // A tab shown in two panes draws its menu in the one the person sees.
  const opened = useSyncExternalStore(subscribePaint, () => (seenCanvas(tab) === canvas.current ? paintSelect(tab) : null));
  const anchor = useRef<HTMLDivElement>(null);
  if (!opened) return null;
  const { box, options, selected } = opened;
  const choose = (index: number | null) => paintAct(tab, { act: 'choose', index });
  // A pick closes the menu too, after it was sent: only a close with no pick says so.
  const closed = (open: boolean) => !open && paintSelect(tab) && choose(null);
  return (
    <>
      <div
        ref={anchor}
        className="pointer-events-none absolute"
        style={{ left: box.x, top: box.y, width: box.width, height: box.height }}
      />
      <M.Root open onOpenChange={closed}>
        <M.Portal>
          <M.Positioner side="bottom" align="start" anchor={anchor} sideOffset={2} collisionPadding={8} className="z-50">
            <M.Popup className={`${floatingSurface} max-h-80 overflow-y-auto p-1`} style={{ minWidth: Math.max(box.width, 120) }}>
              {options.map((o, i) => (
                <div key={i}>
                  {o.group && o.group !== options[i - 1]?.group && <MenuLabel>{o.group}</MenuLabel>}
                  <MenuItem disabled={o.disabled} checked={i === selected} onClick={() => choose(i)}>
                    {o.label}
                  </MenuItem>
                </div>
              ))}
            </M.Popup>
          </M.Positioner>
        </M.Portal>
      </M.Root>
    </>
  );
}

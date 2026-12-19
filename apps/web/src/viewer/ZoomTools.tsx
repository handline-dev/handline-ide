// The zoom buttons a zoomable view shows: zoom out, the percent (a click fits), zoom in, fit.
import { Maximize, Minus, Plus } from 'lucide-react';
import type { ReactNode, RefObject } from 'react';
import { useShortcutButton, type ShortcutId } from '#src/ui/shortcut.ts';

export interface ZoomControls {
  fit: () => void;
  zoomBy: (k: number) => void;
}

export function Tool({
  label,
  on,
  disabled,
  onClick,
  children,
  shortcut,
}: {
  label: string;
  on?: boolean;
  disabled?: boolean;
  onClick?: () => void;
  children: ReactNode;
  /** Its key in the shortcut table: pressing it presses the tool. */
  shortcut?: ShortcutId;
}) {
  const keyed = useShortcutButton(shortcut, { disabled });
  return (
    <button
      {...keyed}
      type="button"
      title={label}
      aria-label={label}
      aria-pressed={on}
      disabled={disabled}
      onClick={onClick}
      className="grid size-8 place-items-center rounded-md text-muted outline-none hover:bg-hover hover:text-fg focus-visible:ring-2 focus-visible:ring-accent disabled:opacity-20 aria-pressed:bg-selected aria-pressed:text-fg"
    >
      {children}
    </button>
  );
}

/** `zoom` is the scale the percent shows: against fit in the picture viewer, against true size in a graph. */
export function ZoomTools({ zoom, disabled, controls }: { zoom: number; disabled?: boolean; controls: RefObject<ZoomControls | null> }) {
  return (
    <>
      <Tool label="Zoom out (-)" disabled={disabled} onClick={() => controls.current?.zoomBy(0.8)}>
        <Minus size={16} />
      </Tool>
      <button
        type="button"
        title="Fit (0)"
        disabled={disabled}
        onClick={() => controls.current?.fit()}
        className="h-8 w-14 rounded-md text-xs text-muted tabular-nums outline-none hover:bg-hover focus-visible:ring-2 focus-visible:ring-accent disabled:opacity-20"
      >
        {`${Math.round(zoom * 100)}%`}
      </button>
      <Tool label="Zoom in (+)" disabled={disabled} onClick={() => controls.current?.zoomBy(1.25)}>
        <Plus size={16} />
      </Tool>
      <Tool label="Fit (0)" disabled={disabled} onClick={() => controls.current?.fit()}>
        <Maximize size={15} />
      </Tool>
    </>
  );
}

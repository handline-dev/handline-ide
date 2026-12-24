// The town's bar as the IDE's controls are drawn, so a switch between them moves nothing: the same height as the IDE's tab strip, its
// buttons at the same places (the sidebar's toggle leaves its place empty: the town covers the sidebar). Town's chunk and the first
// frame before it loads (mode.tsx) both draw it from here.
import { ChevronLeft, ChevronRight } from 'lucide-react';
import type { ReactNode } from 'react';
import { CONTROLS_STRIP } from '#src/ui/layers.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';

/** One less than the strip: the strip's own bottom line is the IDE's tab bar's border. */
export const BAR_HEIGHT = `calc(${CONTROLS_STRIP} - 1px)`;

/** The bar's frame, `children` laid along it from the left. */
export function BarFrame({ children }: { children: ReactNode }) {
  return (
    <div
      className="app-drag layer-drag flex shrink-0 items-start gap-2 border-b border-border pr-2 text-sm"
      // The buttons stand where the IDE's do: right of the window buttons and the toggle's place, as far down as theirs.
      style={{ height: BAR_HEIGHT, paddingTop: 'var(--controls-top, 6px)', paddingLeft: 'calc(8px + var(--lights-w, 0px))' }}
    >
      {children}
    </div>
  );
}

/** Back and Forward, after the empty place of the sidebar's toggle. */
export function BarArrows({ back, forward }: { back: { can: boolean; go: () => void }; forward: { can: boolean; go: () => void } }) {
  return (
    <span className="app-no-drag flex items-center gap-0.5">
      <span className="size-7" aria-hidden />
      <IconButton label="Back" disabled={!back.can} onClick={back.go}>
        <ChevronLeft size={16} />
      </IconButton>
      <IconButton label="Forward" disabled={!forward.can} onClick={forward.go}>
        <ChevronRight size={16} />
      </IconButton>
    </span>
  );
}

// The town's one bar over its picture: where the founder is (the city, or an office with its menu), what that place puts on the right,
// and full screen. Full screen covers the app with the town: the bar is then the window's own strip, with Back and Forward. The place
// fills the bar's two slots from where it is drawn (InBar), so what it shows there keeps its own state.
import { ChevronLeft, ChevronRight, Maximize2, Minimize2 } from 'lucide-react';
import { createContext, useContext, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { CONTROLS_STRIP } from '#src/layout/windowLayer.tsx';
import { setTownFull } from '#src/town/history.ts';
import { ShapeButton } from '#src/town/List.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';

type Slots = { left: HTMLElement | null; right: HTMLElement | null };
const BarSlots = createContext<Slots>({ left: null, right: null });

/** Puts `children` in the town's bar, on its left or its right. */
export function InBar({ side, children }: { side: keyof Slots; children: ReactNode }) {
  const el = useContext(BarSlots)[side];
  return el ? createPortal(children, el) : null;
}

/** The bar, and under it `children`, which fill its slots. */
export function TownBar({ full, children }: { full: boolean; children: ReactNode }) {
  const [left, setLeft] = useState<HTMLElement | null>(null);
  const [right, setRight] = useState<HTMLElement | null>(null);
  return (
    <>
      <div
        className={`flex shrink-0 items-center gap-2 border-b border-border pr-2 text-sm ${full ? 'app-drag layer-drag' : 'h-9 pl-2'}`}
        // Full screen, its words sit right of the window buttons.
        style={full ? { height: CONTROLS_STRIP, paddingLeft: 'calc(16px + var(--lights-w, 0px))' } : undefined}
      >
        {full && (
          <span className="app-no-drag flex items-center gap-0.5">
            <IconButton label="Back" onClick={() => history.back()}>
              <ChevronLeft size={16} />
            </IconButton>
            <IconButton label="Forward" onClick={() => history.forward()}>
              <ChevronRight size={16} />
            </IconButton>
          </span>
        )}
        <span ref={setLeft} className="app-no-drag flex min-w-0 items-center gap-1" />
        <span className="flex-1" />
        <span ref={setRight} className="app-no-drag flex items-center gap-1" />
        <ShapeButton />
        <span className="app-no-drag">
          <IconButton label={full ? 'Exit full screen' : 'Full screen'} onClick={() => setTownFull(!full)}>
            {full ? <Minimize2 size={16} /> : <Maximize2 size={16} />}
          </IconButton>
        </span>
      </div>
      <BarSlots.Provider value={{ left, right }}>{children}</BarSlots.Provider>
    </>
  );
}

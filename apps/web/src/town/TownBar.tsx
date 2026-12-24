// The town's one bar over its picture, the window's own strip: Back and Forward through its places (history.ts), where the founder is
// (the city, or an office with its menu), and what that place puts on the right. The place fills the bar's two slots from where it is drawn (InBar), so what it shows
// there keeps its own state.
import { Search } from 'lucide-react';
import { createContext, useContext, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { BarArrows, BarFrame } from '#src/town/barShape.tsx';
import { PALETTE_KEYS } from '#src/palette/Palette.tsx';
import { openPalette } from '#src/palette/store.ts';
import { useTownPlaces } from '#src/town/history.ts';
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
export function TownBar({ children }: { children: ReactNode }) {
  const [left, setLeft] = useState<HTMLElement | null>(null);
  const [right, setRight] = useState<HTMLElement | null>(null);
  const places = useTownPlaces();
  return (
    <>
      <BarFrame>
        <BarArrows back={{ can: places.can(-1), go: () => places.go(-1) }} forward={{ can: places.can(1), go: () => places.go(1) }} />
        <span ref={setLeft} className="app-no-drag flex h-7 min-w-0 items-center gap-1" />
        <span className="flex-1" />
        <span ref={setRight} className="app-no-drag flex h-7 items-center gap-1" />
        <IconButton label={PALETTE_KEYS ? `Search ${PALETTE_KEYS}` : 'Search'} className="app-no-drag" onClick={openPalette}>
          <Search size={16} />
        </IconButton>
        <ShapeButton />
      </BarFrame>
      <BarSlots.Provider value={{ left, right }}>{children}</BarSlots.Provider>
    </>
  );
}

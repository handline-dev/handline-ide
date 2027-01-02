// The menu of the piece right-clicked in an office, ahead of the office's own: Rotate for a kind that turns, Delete where it can be
// taken out. The piece stays picked (Arrange.tsx outlines it), so Rotate again or R keeps turning it.
import { RotateCwSquare, Trash2 } from 'lucide-react';
import type { Office as KeptOffice } from '@handline/client';
import { sameLayout, type OfficeLayout } from '#src/town/offer.ts';
import type { Held, Arranging } from '#src/town/useArrange.ts';
import { ArrangeOver } from '#src/town/Arrange.tsx';
import { ContextMenu, MenuItem, MenuSeparator } from '#src/ui/Menu.tsx';
import type { PointerEvent, ReactNode } from 'react';
import { PICK_AT, PieceMenuItems } from '#src/town/pieceContext.ts';
import type { Drawn } from '#src/town/office.ts';

/** The office as the daemon keeps it, for the pieces' menu outside Arrange: where the one who may arrange it sees what it keeps drawn.
 *  Not arranged yet, what is drawn (`offer`) may not be what the daemon keeps; arranged, none is offered and it is drawn from the layout. */
export function heldToPick(held: KeptOffice | null, offer: OfficeLayout | null, allowed: boolean): Held | null {
  if (!allowed || !held?.may.arrange || !held.layout) return null;
  return !offer || sameLayout(offer, held.layout) ? { version: held.version, layout: held.layout } : null;
}

/** The items of the picked piece, and a line under them when the office's own follow (`more`); none with nothing picked. */
export function PieceItems({ a, more }: { a: Arranging; more: boolean }) {
  const piece = a.picked;
  if (!piece) return null;
  const turns = a.turnable(piece);
  const removes = a.removable(piece);
  if (!turns && !removes) return null;
  return (
    <>
      {turns && (
        <MenuItem icon={<RotateCwSquare size={14} />} end="R" onClick={() => a.turn(piece)}>
          Rotate
        </MenuItem>
      )}
      {removes && (
        <MenuItem icon={<Trash2 size={14} />} danger onClick={() => a.remove(piece)}>
          Delete
        </MenuItem>
      )}
      {more && <MenuSeparator />}
    </>
  );
}

/** A press of the right button, or of the left with Control, on something laid over the picture (a person or a desk to click): sent on to
 *  the picture's canvas at the same point, so the piece under it is picked as it is anywhere else. */
function forwardSecondary(e: PointerEvent<HTMLElement>) {
  // A press in a card drawn outside the office (a portal bubbles here too) is not on the picture.
  if (!e.currentTarget.contains(e.target as Node)) return;
  const canvas = e.currentTarget.querySelector('canvas[data-office]');
  if (!canvas || e.target === canvas || !(e.button === 2 || (e.button === 0 && e.ctrlKey))) return;
  canvas.dispatchEvent(new CustomEvent(PICK_AT, { detail: { clientX: e.clientX, clientY: e.clientY } }));
}

/** What a right-click on the office floor opens: the picked piece's items, then `menu`, the office's own. Arranged (`open`), the piece's
 *  alone, and none with no piece picked. */
export function FloorMenu({
  a,
  open,
  menu,
  off,
  children,
}: {
  a: Arranging;
  open: boolean;
  menu: ReactNode;
  off: boolean;
  children: ReactNode;
}) {
  const piece = <PieceItems a={a} more={!open && !!menu} />;
  return (
    <ContextMenu
      items={
        <>
          {piece}
          {!open && menu}
        </>
      }
      disabled={off || (open ? !a.picked : !menu)}
    >
      <PieceMenuItems value={piece}>
        <div className="contents" onPointerDownCapture={forwardSecondary}>
          {children}
        </div>
      </PieceMenuItems>
    </ContextMenu>
  );
}

/** The picked piece outlined, outside Arrange: in the office `held` keeps, `drawn` `scale` times as big. */
export const PickedOutline = ({ held, a, drawn, scale }: { held: Held; a: Arranging; drawn: Drawn; scale: number }) => (
  <ArrangeOver a={a} layout={held.layout} tall={drawn.plan.tall} toPixel={drawn.ground.toPixel} scale={scale} bar={false} />
);

// Requests' list sections: a heading with a box that picks every row of it, over rows that open and close their height.
import type { ReactNode } from 'react';
import { pickAllState, pickGroup, type Picked } from '@handline/app-core/requests';
import { ArrowDown, ArrowUp, ChevronRight } from 'lucide-react';
import { GrowList } from '#src/ui/Grow.tsx';
import { usePick } from '#src/requests/RowMenu.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { UnreadDot } from '#src/ui/Dot.tsx';
import { PIN_STYLE, usePin, type PinName } from '#src/requests/listPlace.tsx';

/** A section's rows: one that comes or goes opens or closes its height, and the rest move to their new places (a row whose time
 *  changed moves to its new place in the order). */
export function Rows({ children }: { children?: ReactNode }) {
  return (
    <div className="flex flex-col">
      <GrowList>{children}</GrowList>
    </div>
  );
}

const UNPICKED = false;

/** A section that folds to its heading, which then says `end` at its right, and a dot when a row in it is `fresh`. */
type Fold = { open: boolean; setOpen: (open: boolean) => void; end?: string; fresh?: boolean };

/** A section of the list. In select mode its title holds a box that picks every row of it, beside picks in other sections. */
export function Section({
  title,
  rows,
  count = rows.length,
  empty,
  action,
  fold,
  pin,
  icon,
  children,
}: {
  title: string;
  /** The rows it picks from; `count`, every row it shows (another cluster's too), null while that is not known. */
  rows: Picked[];
  count?: number | null;
  empty: string;
  action?: ReactNode;
  fold?: Fold;
  /** One of the three main sections: its header has the icon, an arrow toward its rows and a press that goes to its top, and Your
   * turn and Done stick to the list's top or foot, In progress to its top. */
  pin?: PinName;
  icon?: ReactNode;
  children?: ReactNode;
}) {
  const pick = usePick();
  const place = usePin();
  const keep = useKeepPlace(fold?.open);
  const open = !fold || fold.open;
  // The box stands for one kind: the kind picked, else the top row's.
  const kind = pick?.picked.values().next().value ?? rows[0];
  const ofKind = kind ? rows.filter((r) => pickGroup(r) === pickGroup(kind)) : rows;
  const all = pick ? pickAllState(ofKind, pick.picked) : 'none';
  const arrow = pin ? place.arrows[pin] : null;
  const Arrow = arrow === 'down' ? ArrowDown : ArrowUp;
  const toggle = () => {
    if (!fold || !pin) return;
    // Opened from the top, so its rows show under its header instead of being scrolled away as rows that only arrived. Folded, what
    // is picked in it is not picked any more.
    if (open) pick?.pickAll(rows, UNPICKED);
    else place.go(pin, { instant: true });
    fold.setOpen(!open);
  };
  const head = (
    // The section's name stays under the tab bar while its rows pass below it.
    <h2
      className={`flex min-h-9 items-center gap-2.5 border-b border-border bg-bg px-2 text-sm font-medium text-fg sticky ${pin ? 'z-30' : 'z-20'}`}
      style={pin ? PIN_STYLE[pin] : { top: 'var(--stick, 0px)' }}
    >
      {fold && !pin && (
        <button
          type="button"
          {...keep}
          aria-expanded={open}
          onClick={() => fold.setOpen(!open)}
          className="flex min-h-9 min-w-0 flex-1 items-center gap-1.5 text-left"
        >
          <ChevronRight size={14} aria-hidden className={`shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />
          {title}
          <span className="text-muted tabular-nums">{count}</span>
          {!open && fold.fresh && <UnreadDot label="New" />}
          {!open && fold.end && <span className="ml-auto text-xs font-normal text-muted tabular-nums">{fold.end}</span>}
        </button>
      )}
      {pick?.selecting && open && rows.length > 0 && (
        <input
          type="checkbox"
          aria-label={`Pick every row of ${title}`}
          title={`Pick every row of ${title}`}
          checked={all === 'all'}
          ref={(box) => {
            if (box) box.indeterminate = all === 'some';
          }}
          onChange={() => pick.pickAll(ofKind, all !== 'all')}
          className="size-4 accent-accent"
        />
      )}
      {pin && (
        // One that folds is pressed open and shut; another goes to its top.
        <button
          type="button"
          {...keep}
          aria-expanded={fold?.open}
          onClick={() => (fold ? toggle() : place.go(pin))}
          className="flex min-h-9 min-w-0 flex-1 items-center gap-2.5 text-left"
        >
          {icon}
          <span>{title}</span>
          <span className="text-muted tabular-nums">{count}</span>
          {fold ? (
            <ChevronRight size={14} aria-hidden className={`ml-auto shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />
          ) : (
            arrow && <Arrow size={14} aria-hidden className="ml-auto shrink-0 text-accent" />
          )}
        </button>
      )}
      {!fold && !pin && (
        <>
          <span>{title}</span>
          <span className="flex-1 text-muted tabular-nums">{count ? count : ''}</span>
        </>
      )}
      {action}
    </h2>
  );
  const body = (
    <>
      {open && <Rows>{children}</Rows>}
      {count === 0 && empty && <p className="px-2 py-3 text-muted">{empty}</p>}
    </>
  );
  // A main section's header is a child of the whole list, so it can stick past the end of its own rows.
  if (pin)
    return (
      <>
        <div data-pin={pin} aria-hidden className="h-0" />
        {head}
        <div data-pin-rows={pin}>{body}</div>
      </>
    );
  return (
    <section className="flex flex-col">
      {head}
      {body}
    </section>
  );
}

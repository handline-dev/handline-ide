// The other people of the board on the page (others.ts places them): a click on one opens their card, in an office and by the HQ alike; by the
// HQ, their names and, over one on the phone, the phone.
import { Popover as P } from '@base-ui/react/popover';
import { Smartphone } from 'lucide-react';
import { useState, type ComponentProps } from 'react';
import { lookOf } from '@handline/app-core/look';
import { PersonWaitsCard } from '#src/settings/PersonWaits.tsx';
import type { Ground } from '#src/town/founder.tsx';
import type { Person } from '#src/town/model.ts';
import { textWidth } from '#src/town/nameBadge.tsx';
import { lineUp } from '#src/town/names.ts';
import type { StandsByHq } from '#src/town/others.ts';
import { NAME_HALO, NAME_INK } from '#src/town/palette.ts';
import { figureSpan, type Box } from '#src/town/people.ts';
import { headOver, STANDING } from '#src/town/poses.ts';
import { boxOn, WalkerName } from '#src/town/walking.tsx';
import { closesOnLeave } from '#src/ui/leave.ts';
import { floatingSurface } from '#src/ui/Popover.tsx';

/** What takes the click on one of them: their card, never a chat. */
export function OtherTarget({ person, ...place }: { person: Person } & ComponentProps<'button'>) {
  const [open, setOpen] = useState(false);
  return (
    <P.Root open={open} onOpenChange={(next) => setOpen(next)}>
      <P.Trigger
        render={
          <button
            type="button"
            aria-label={person.name}
            className="pointer-events-auto absolute cursor-pointer rounded-sm outline-accent hover:outline focus-visible:outline data-[popup-open]:outline"
            {...place}
          />
        }
      />
      <P.Portal>
        <P.Positioner side="right" align="start" sideOffset={6} collisionPadding={8} className="z-50">
          <P.Popup className={`${floatingSurface} p-1`} {...closesOnLeave(() => setOpen(false))}>
            <PersonWaitsCard person={person.key} />
          </P.Popup>
        </P.Positioner>
      </P.Portal>
    </P.Root>
  );
}

/** Half the phone's plate across, in picture pixels, and how far over the head its middle is. */
const [PLATE, OVER] = [6, 9];

/** The phone over the head of one on it, about the plate's middle. */
const PhoneMark = () => (
  <>
    <rect x={-PLATE} y={-PLATE} width={2 * PLATE} height={2 * PLATE} rx={3} fill={NAME_HALO} stroke={NAME_INK} strokeWidth={0.7} />
    <Smartphone x={-4} y={-4} size={8} strokeWidth={2.4} color={NAME_INK} />
  </>
);

/** Those by the HQ, over the city's picture drawn `scale` times its pixels: each one's target, the phone, never
 *  smaller on screen than its plate, and up close the name. */
export function PeopleByHq({
  others,
  ground,
  scale,
  arranging,
}: {
  others: readonly StandsByHq[];
  ground: Ground;
  scale: number;
  /** The city is being arranged: a click opens nothing. */
  arranging: boolean;
}) {
  const stood = others.map((o) => ({ ...o, box: figureAt(o, ground), feet: ground.toPixel(o.at[0], 0, o.at[1]) }));
  const font = 11 / scale;
  const names = lineUp(
    stood.map(({ name, feet: [x, y] }) => ({ item: name, x, y, text: name })),
    font,
    (text) => textWidth(text, font),
  );
  return (
    <>
      <svg className="pointer-events-none absolute top-0 left-0 overflow-visible">
        <g transform={`scale(${scale})`}>
          {scale >= 1 &&
            names.map((n) => (
              <g key={n.x} transform={`translate(${n.x} ${n.y})`}>
                <WalkerName text={n.text} size={font} halo={2.5 / scale} />
              </g>
            ))}
          {stood
            .filter((o) => o.phone)
            .map(({ person, box, feet: [x] }) => (
              <g key={person.key} transform={`translate(${x} ${box.y}) scale(${Math.max(1, 1 / scale)}) translate(0 ${-OVER})`}>
                <PhoneMark />
              </g>
            ))}
        </g>
      </svg>
      {!arranging &&
        stood.map(({ person, box: { x, y, w, h } }) => (
          <OtherTarget key={person.key} person={person} style={{ left: x * scale, top: y * scale, width: w * scale, height: h * scale }} />
        ))}
    </>
  );
}

/** The box of a standing person's figure on `ground`, from the top of its head, in the columns it takes. */
function figureAt({ person, at }: StandsByHq, ground: Ground): Box {
  const look = lookOf(person);
  const cell = boxOn(ground, STANDING.sheet, at);
  const span = figureSpan({ box: cell, pose: STANDING, look });
  const tall = (cell.h * headOver(STANDING, look)) / STANDING.sheet.cell[1];
  return { ...span, y: cell.y + cell.h - tall, h: tall };
}

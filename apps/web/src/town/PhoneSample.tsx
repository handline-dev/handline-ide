// What the phone's Town page draws only in a sample office (phoneScene.ts Sample): the founder at their desk with a "You" name, the bubble
// over whoever speaks, and the papers carried from desk to desk.
import { useEffect } from 'react';
import { Label, nameSize } from '#src/town/Cast.tsx';
import type { Crowd } from '#src/town/crowd.ts';
import type { Founder, Walker } from '#src/town/founder.tsx';
import { textWidth } from '#src/town/nameBadge.tsx';
import { LINE } from '#src/town/names.ts';
import type { Drawn } from '#src/town/office.ts';
import { BUBBLE_PX, type Cast } from '#src/town/people.ts';
import { YOU, type Sample } from '#src/town/phoneScene.ts';
import { MAIL_BUBBLE } from '#src/town/sheet.ts';

/** The founder seated in the chair of their desk `mine`, who never gets up. */
export function seatedAt(mine: Cast['mine']): Founder {
  const me: Walker | null = mine ? { at: mine.seat, facing: mine.down ? 'down' : 'up', walked: 0, moving: false, seated: true } : null;
  return { get: () => me, subscribe: () => () => {} } as unknown as Founder;
}

/** Walks each paper of `gives` once. */
export function useGiven(crowd: Crowd, gives: Sample['gives']) {
  const { n, from, to } = gives ?? { n: null, from: '', to: '' };
  useEffect(() => {
    if (n !== null) crowd.errand(from, to);
  }, [crowd, n, from, to]);
}

/** The founder's name, as high as the lead's beside them or a line over it where the two would meet, and the bubble over the one of the two who speaks. */
export function Talk({ drawn: { cast, ground }, sample, scale }: { drawn: Drawn; sample: Sample; scale: number }) {
  const lead = cast.names.find((n) => n.person.key === sample.lead);
  if (!lead || !cast.mine) return null;
  const font = nameSize(scale);
  const top = lead.y - font;
  const [x, z] = cast.mine.seat;
  const you = ground.toPixel(x, 0, z)[0];
  // Half of each name and the space between two.
  const meet = (textWidth(lead.person.name, font) + textWidth('You', font) + font) / 2;
  const mine = Math.abs(you - lead.x) < meet ? top - font * LINE : top;
  const over = sample.talks === YOU ? you : sample.talks === sample.lead ? lead.x : null;
  return (
    <g className="pointer-events-none">
      <g transform={`translate(${you} ${mine})`}>
        <Label font={font} text="You" />
      </g>
      {over !== null && (
        <image
          href={MAIL_BUBBLE}
          x={over - BUBBLE_PX / 2}
          y={mine - BUBBLE_PX}
          width={BUBBLE_PX}
          height={BUBBLE_PX}
          style={{ imageRendering: 'pixelated' }}
        />
      )}
    </g>
  );
}

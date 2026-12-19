// A globe right of the name of each agent with a web page open (its browser screen), the sidebar's Globe: its page's title and site on
// hover, the page in a town window on a click. In the wait colour while the agent waits on the founder.
import { Tooltip as T } from '@base-ui/react/tooltip';
import type { AgentScreen } from '@handline/client';
import { Globe } from 'lucide-react';
import { useRef } from 'react';
import { usePageOpen } from '#src/tools/OpenPage.tsx';
import { GLOBE, GLOBE_GAP, linedNames, nameSize } from '#src/town/Cast.tsx';
import { textWidth } from '#src/town/nameBadge.tsx';
import { useWalking, type Crowd } from '#src/town/crowd.ts';
import type { House, Person } from '#src/town/model.ts';
import type { Drawn } from '#src/town/office.ts';
import { NAME_HALO } from '#src/town/palette.ts';
import { useSpots, type Spot } from '#src/town/spots.ts';

/** White as the names' halo, the globe's ring and its lines, whatever the theme, as the picture is. */
const RING = { color: NAME_HALO, boxShadow: `0 0 0 1px ${NAME_HALO}` };
/** Where a name's letters are centred, down from its top, in its heights. */
const MIDDLE = 0.62;

export function Globes({ house, crowd, scale }: { house: House; crowd: Crowd; scale: number }) {
  const walking = useWalking(crowd);
  const root = useRef<HTMLDivElement>(null);
  useSpots(root, (d) => spotsOf(d, walking, scale), scale);
  return (
    <div ref={root} className="pointer-events-none absolute inset-0">
      {house.people
        .filter((p) => p.pages?.length)
        .map((p) => (
          <PageGlobe key={p.key} person={p} pages={p.pages!} />
        ))}
    </div>
  );
}

const siteOf = (url?: string) => {
  try {
    return url ? new URL(url).host : '';
  } catch {
    return url ?? '';
  }
};

function PageGlobe({ person, pages }: { person: Person; pages: AgentScreen[] }) {
  const open = usePageOpen(person.key, pages[0]);
  const waits = person.activity === 'you';
  return (
    <T.Root>
      <T.Trigger
        delay={150}
        render={
          <button
            type="button"
            data-at={person.key}
            aria-label={`${person.name}'s web page`}
            className={`pointer-events-auto absolute grid cursor-pointer place-items-center rounded-full ${waits ? 'bg-waiting' : 'bg-accent'}`}
            style={RING}
            {...open}
          />
        }
      >
        <Globe size={10} strokeWidth={2.25} aria-hidden />
      </T.Trigger>
      <T.Portal>
        <T.Positioner side="top" sideOffset={6} className="z-50">
          <T.Popup className="flex flex-col gap-1 rounded-md bg-fg px-2 py-1 text-xs text-bg">
            {pages.map((page) => (
              <span key={page.web_tab ?? page.url} className="flex flex-col">
                <span className="font-medium">{page.title || siteOf(page.url) || 'Web page'}</span>
                {page.title && <span className="opacity-70">{siteOf(page.url)}</span>}
              </span>
            ))}
          </T.Popup>
        </T.Positioner>
      </T.Portal>
    </T.Root>
  );
}

/** Each globe's box by its agent's key: right of its name as the names are lined up (Cast.tsx), none for one walking. */
function spotsOf(d: Drawn, walking: ReadonlySet<string>, scale: number): Map<string, Spot> {
  const font = nameSize(scale);
  const [size, gap] = [font * GLOBE, font * GLOBE_GAP];
  return new Map(
    linedNames(d, { walking, font })
      .filter((l) => l.item.key.startsWith('name:'))
      .map((l) => [
        l.item.key.slice('name:'.length),
        { x: l.x + (textWidth(l.text, font) + (l.lead ?? 0)) / 2 + gap, y: l.y + font * MIDDLE - size / 2, w: size, h: size },
      ]),
  );
}

// Help: what the marks mean in the IDE and the town, the keys, and the town's places. A tab of its own in the IDE, a town window in the town, opened from
// the sidebar's foot or the city's help post.
import type { ReactNode } from 'react';
import { PALETTE_KEYS } from '#src/palette/Palette.tsx';
import { MAIL_BUBBLE, SWATCH } from '#src/town/mode.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { MAC } from '#src/ui/keys.ts';
import { Page } from '#src/ui/Page.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';

const MOD = MAC ? '⌘' : 'Ctrl';
const ALT = MAC ? '⌥' : 'Alt';

const square = (background: string) => <span className="size-3 rounded-sm" style={{ background }} />;
const pill = (fill: string, text: string) => (
  <span
    className="flex h-4 min-w-4 items-center justify-center rounded-full px-1 text-xs font-bold text-accent-fg"
    style={{ background: fill }}
  >
    {text}
  </span>
);
const keys = (...k: string[]) => (
  <span className="flex gap-1">
    {k.map((key) => (
      <kbd key={key} className="rounded-sm border border-border px-1 font-sans text-xs text-muted">
        {key}
      </kbd>
    ))}
  </span>
);

const TOWN: [ReactNode, string][] = [
  [keys('←', '↑', '→', '↓'), 'Walk'],
  [keys('W', 'A', 'S', 'D'), 'Walk'],
  [keys('M'), 'Whole town'],
  [keys('/'), 'Find a workspace or person'],
];
/** A state's IDE mark, then the town's sign of it where the town has one: the two share the state's colour. */
const both = (ide: ReactNode, town?: ReactNode) => (
  <span className="flex items-center gap-2">
    {ide}
    {town}
  </span>
);
const MARKS: [ReactNode, string][] = [
  [both(<ActivityIcon act="working" />, square(SWATCH.lit)), 'Working'],
  [both(<ActivityIcon act="waking" />), 'Starting'],
  [both(<ActivityIcon act="you" />), 'Your turn'],
  [both(<ActivityIcon act="held" />), 'Waiting on another task'],
  [both(<ActivityIcon act="error" />, square(SWATCH.stopped)), 'Stopped on a fault'],
  [both(<ActivityIcon act="resting" />, square(SWATCH.dark)), 'Idle'],
  [both(<ActivityIcon act="asleep" />), 'Asleep'],
  [square(SWATCH.empty), 'Nobody at work'],
  [pill('var(--color-danger)', '1'), 'Your turn, or unread messages'],
  [<img src={MAIL_BUBBLE} alt="" className="size-4 [image-rendering:pixelated]" />, 'Wrote to you, unread'],
];
const PLACES: [string, string][] = [
  ['Your HQ', 'Pinned agents, your desk'],
  ['Requests', 'What waits on you'],
  ['Tasks', 'All tasks'],
  ['Settings', 'Accounts, agents, devices'],
  ['Office board', 'Workspace page'],
  ['+ New workspace', 'Add a workspace'],
];
/** The first things a person does, and where each is. */
const START: [string, string][] = [
  ['Give work', 'Write to an agent in its chat'],
  ['New agent', '+ on a workspace heading'],
  ['New workspace', 'Add workspace, under the agents'],
  ['Town', 'IDE at the bottom left, then Town'],
];
const APP: [ReactNode, string][] = [
  ...(PALETTE_KEYS ? [[keys(PALETTE_KEYS), 'Search'] as [ReactNode, string]] : []),
  [keys(MOD, 'B'), 'Sidebar'],
  [keys(`${MOD} click`), 'Open in a new tab'],
  [keys(`${ALT} click`), 'Open beside'],
];

function Section({ title, rows }: { title: string; rows: [ReactNode, string][] }) {
  return (
    <section className="flex flex-col gap-1.5 border-b border-border py-4 last:border-b-0">
      <h2 className="text-xs font-medium text-muted">{title}</h2>
      {rows.map(([mark, word], i) => (
        <div key={i} className="flex items-center gap-3 text-sm">
          <span className="flex w-28 shrink-0 items-center">{mark}</span>
          {word}
        </div>
      ))}
    </section>
  );
}

export function Help() {
  return (
    <ScrollFade keep="help" className="min-h-0 flex-1">
      <Page>
        <Section title="Start" rows={START.map(([what, where]) => [<span className="font-medium">{what}</span>, where])} />
        <Section title="Marks" rows={MARKS} />
        <Section title="In the IDE" rows={APP} />
        <Section title="In the town" rows={TOWN} />
        <Section title="Places" rows={PLACES.map(([place, word]) => [<span className="font-medium">{place}</span>, word])} />
      </Page>
    </ScrollFade>
  );
}

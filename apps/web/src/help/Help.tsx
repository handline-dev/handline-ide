// Help: the keys, and what the town's windows, marks and places mean. A tab of its own in the IDE, a town window in the town, opened from
// the sidebar's foot or the city's help post.
import type { ReactNode } from 'react';
import { PALETTE_KEYS } from '#src/palette/Palette.tsx';
import { SWATCH } from '#src/town/palette.ts';
import { MAIL_BUBBLE } from '#src/town/people.ts';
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
  [keys('/'), 'Find a team or person'],
];
const MARKS: [ReactNode, string][] = [
  [square(SWATCH.lit), 'Working'],
  [square(SWATCH.dark), 'Idle'],
  [square(SWATCH.stopped), 'Stopped'],
  [square(SWATCH.empty), 'Nobody at work'],
  [pill('var(--warning)', '!'), 'Waiting for you'],
  [pill('var(--danger)', '1'), 'Decisions, unread messages'],
  [<img src={MAIL_BUBBLE} alt="" className="size-4 [image-rendering:pixelated]" />, 'Wrote to you, unread'],
];
const PLACES: [string, string][] = [
  ['Your HQ', 'Pinned agents, your desk'],
  ['Queue at its door', 'Agents waiting for you'],
  ['Mail', 'Unread messages'],
  ['Tasks', 'All tasks'],
  ['Settings', 'Accounts, agents, devices'],
  ['Usage', 'Meter: week left'],
  ['Office board', 'Team page'],
  ['+ New team', 'Add a team'],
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
        <Section title="In the town" rows={TOWN} />
        <Section title="Marks" rows={MARKS} />
        <Section title="Places" rows={PLACES.map(([place, word]) => [<span className="font-medium">{place}</span>, word])} />
        <Section title="In the IDE" rows={APP} />
      </Page>
    </ScrollFade>
  );
}

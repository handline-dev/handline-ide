// Help: the first steps, the keys, what is new and where to send feedback; each mark explains itself on click. A tab of its own in the IDE, a town window in the town, opened from
// the sidebar's foot or the founder's desk in the town.
import { keyLabel, keysOf, releasesPage, SHORTCUTS, type ShortcutId } from '@handline/app-core/shared';
import { ArrowUpRight, MessageSquare } from 'lucide-react';
import type { ReactNode } from 'react';
import { useShellInstalled } from '#src/shell-values.ts';
import { Button } from '#src/ui/Button.tsx';
import { MAC } from '#src/ui/keys.ts';
import { startTour, useTourTotal } from '#src/ui/marksTour.ts';
import { Page } from '#src/ui/Page.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';

const MOD = MAC ? '⌘' : 'Ctrl';
const ALT = MAC ? '⌥' : 'Alt';

const keys = (...k: string[]) => (
  <span className="flex gap-1">
    {k.map((key) => (
      <kbd key={key} className="rounded-sm border border-border px-1 font-sans text-xs text-muted">
        {key}
      </kbd>
    ))}
  </span>
);

/** A shortcut's row from the table: its first key, and its label; none where the key does not exist on this keyboard. */
const row = (id: ShortcutId): [ReactNode, string][] => {
  const first = keysOf(id)[0];
  return first ? [[keys(keyLabel(first)), SHORTCUTS[id].label]] : [];
};
const WALK = ['town.left', 'town.up', 'town.right', 'town.down'] as const;
/** The walk keys, one row per set (the arrows, then WASD). */
const walkRows = (): [ReactNode, string][] => [0, 1].map((n) => [keys(...WALK.map((id) => keyLabel(keysOf(id)[n] ?? ''))), 'Walk']);
const TOWN: [ReactNode, string][] = [...walkRows(), ...row('town.overview'), ...row('town.find'), ...row('town.pin'), ...row('town.next')];
const TASK = (['task.approve', 'task.approveMain', 'task.sendBack', 'task.reply', 'task.assign', 'task.giveBack'] as const).flatMap(row);
const REQUESTS = (['requests.next', 'requests.prev'] as const).flatMap(row);
/** The first things a person does, and where each is. */
const START: [string, string][] = [
  ['Give work', 'Tasks > New task'],
  ['New agent', '+ on a workspace heading'],
  ['New workspace', '+ New workspace, under the agents'],
  ['Town', 'Bottom left: IDE | Town'],
];
const APP: [ReactNode, string][] = [
  ...row('app.palette'),
  ...row('app.sidebar'),
  [keys(`${MOD} click`), 'Open in a new tab'],
  [keys(`${ALT} click`), 'Open beside'],
];

function Section({ title, rows }: { title: string; rows: [ReactNode, ReactNode][] }) {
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

/** What is new, and where to send feedback: both on the app's own repository, when the app knows it. */
function Links() {
  const repo = useShellInstalled()?.repo;
  if (!repo) return null;
  const go = (url: string) => () => window.open(url, '_blank', 'noreferrer');
  return (
    <section className="flex gap-2 py-4">
      <Button icon={<ArrowUpRight />} onClick={go(releasesPage(repo, null))}>
        What is new
      </Button>
      <Button icon={<MessageSquare />} onClick={go(`https://github.com/${repo}/issues/new`)}>
        Send feedback
      </Button>
    </section>
  );
}

export function Help() {
  const total = useTourTotal();
  // The tour of the marks on the agent rows, run again from here; none while no mark is on screen.
  const tour: [ReactNode, ReactNode][] = total
    ? [
        [
          <span className="font-medium">Row marks</span>,
          <button type="button" onClick={startTour} className="text-accent">
            {`Take the tour, ${total} ${total === 1 ? 'step' : 'steps'} ›`}
          </button>,
        ],
      ]
    : [];
  return (
    <ScrollFade keep="help" className="min-h-0 flex-1">
      <Page>
        <Section
          title="Start"
          rows={[...START.map(([what, where]): [ReactNode, ReactNode] => [<span className="font-medium">{what}</span>, where]), ...tour]}
        />
        <Section title="In the IDE" rows={APP} />
        <Section title="In a task" rows={TASK} />
        <Section title="In Requests" rows={REQUESTS} />
        <Section title="In the town" rows={TOWN} />
        <Links />
      </Page>
    </ScrollFade>
  );
}

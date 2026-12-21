// Help: what the marks mean in the IDE and the town, the keys, and the town's places. A tab of its own in the IDE, a town window in the town, opened from
// the sidebar's foot or the city's help post.
import { keyLabel, keysOf, SHORTCUTS, type ShortcutId } from '@handline/app-core/shared';
import type { ReactNode } from 'react';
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

/** A shortcut's row from the table: its first key, and its label; none where the key does not exist on this keyboard. */
const row = (id: ShortcutId): [ReactNode, string][] => {
  const first = keysOf(id)[0];
  return first ? [[keys(keyLabel(first)), SHORTCUTS[id].label]] : [];
};
const WALK = ['town.left', 'town.up', 'town.right', 'town.down'] as const;
/** The walk keys, one row per set (the arrows, then WASD). */
const walkRows = (): [ReactNode, string][] => [0, 1].map((n) => [keys(...WALK.map((id) => keyLabel(keysOf(id)[n] ?? ''))), 'Walk']);
const TOWN: [ReactNode, string][] = [...walkRows(), ...row('town.overview'), ...row('town.find')];
const TASK = (['task.approve', 'task.approveMain', 'task.sendBack', 'task.reply', 'task.assign', 'task.giveBack'] as const).flatMap(row);
const REQUESTS = (['requests.next', 'requests.prev'] as const).flatMap(row);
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
  [both(<ActivityIcon act="error" />, square(SWATCH.stopped)), 'Stopped'],
  [both(<ActivityIcon act="resting" />, square(SWATCH.dark)), 'Idle'],
  [both(<ActivityIcon act="asleep" />), 'Asleep'],
  [square(SWATCH.empty), 'Nobody at work'],
  [pill('var(--color-danger)', '1'), 'Your turn, or unread messages'],
  [<img src={MAIL_BUBBLE} alt="" className="size-4 [image-rendering:pixelated]" />, 'Wrote to you, unread'],
];
const PLACES: [string, string][] = [
  ['Your HQ', 'Pinned agents, your desk'],
  ['Requests', 'Your turn'],
  ['Tasks', 'All tasks'],
  ['Settings', 'Accounts, agents, devices'],
];
/** The first things a person does, and where each is. */
const START: [string, string][] = [
  ['Give work', 'Tasks > New task'],
  ['New agent', '+ on a workspace heading'],
  ['New workspace', '+ New workspace, under the agents'],
  ['Town', 'Bottom left: IDE | Town'],
];
/** Each Handline word beside the one a person knows from Claude Code or GitHub. */
const FROM_CLAUDE: [string, string][] = [
  ['Agent', 'claude session, kept'],
  ['Lead', 'main session'],
  ['Helper', 'subagent'],
  ['What it learned', 'CLAUDE.md line'],
  ['Your preferences', 'personal CLAUDE.md'],
  ['Conversation summarized', '/compact'],
  ['Allow / Deny', 'permission prompt'],
  ['AI account', '/login'],
  ['Idle', 'prompt cache warm'],
  ['Asleep', 'prompt cache ended'],
];
const FROM_GITHUB: [string, string][] = [
  ['Workspace', 'repository'],
  ['Task', 'issue, assigned'],
  ['Draft', 'draft issue'],
  ['Requests', 'review queue'],
  ['Your turn', 'review requested'],
  ['Ready', 'pull request'],
  ['Approve / Send back', 'Approve / Request changes'],
];
const APP: [ReactNode, string][] = [
  ...row('app.palette'),
  ...row('app.sidebar'),
  [keys(`${MOD} click`), 'Open in a new tab'],
  [keys(`${ALT} click`), 'Open beside'],
];

function Section({ title, rows, wide = false }: { title: string; rows: [ReactNode, ReactNode][]; wide?: boolean }) {
  return (
    <section className="flex flex-col gap-1.5 border-b border-border py-4 last:border-b-0">
      <h2 className="text-xs font-medium text-muted">{title}</h2>
      {rows.map(([mark, word], i) => (
        <div key={i} className="flex items-center gap-3 text-sm">
          <span className={`flex shrink-0 items-center ${wide ? 'w-44' : 'w-28'}`}>{mark}</span>
          {word}
        </div>
      ))}
    </section>
  );
}

const Words = ({ title, rows }: { title: string; rows: [string, string][] }) => (
  <Section
    wide
    title={title}
    rows={rows.map(([ours, known]) => [<span className="font-medium">{ours}</span>, <span className="font-mono text-muted">{known}</span>])}
  />
);

export function Help() {
  return (
    <ScrollFade keep="help" className="min-h-0 flex-1">
      <Page>
        <Section title="Start" rows={START.map(([what, where]) => [<span className="font-medium">{what}</span>, where])} />
        <Words title="Words · from Claude Code" rows={FROM_CLAUDE} />
        <Words title="Words · from GitHub" rows={FROM_GITHUB} />
        <Section title="Marks" rows={MARKS} />
        <Section title="In the IDE" rows={APP} />
        <Section title="In a task" rows={TASK} />
        <Section title="In Requests" rows={REQUESTS} />
        <Section title="In the town" rows={TOWN} />
        <Section title="Places" rows={PLACES.map(([place, word]) => [<span className="font-medium">{place}</span>, word])} />
      </Page>
    </ScrollFade>
  );
}

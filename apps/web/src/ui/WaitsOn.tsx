// Why an agent at rest waits, in one line: what the viewer must do, then who else acts on which task.
import { Fragment } from 'react';
import { useNameOf } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { Linked } from '#src/ui/Markdown.tsx';
import { type Part, waitParts, type Waited } from '#src/ui/waitWords.ts';

/** "Waits on you · Run 3 drafts of <task> · lander · Up next <task>". Each number is the same task link as in chat text. */
export function WaitsLine({ tasks }: { tasks: readonly Waited[] }) {
  const me = useMe();
  const { mine, others } = waitParts(tasks, me);
  return (
    <span className="text-xs text-muted">
      {/* eslint-disable-next-line handline/copy -- the approved words: the parts after it already say "Your turn on" */}
      {mine.length > 0 && <span className="font-medium text-warning">Waits on you</span>}
      {mine.map((p) => (
        <Fragment key={p.text + p.tasks[0]}>
          {' · '}
          <span className="text-fg">
            <PartWords p={p} />
          </span>
        </Fragment>
      ))}
      {others.map((p, i) => (
        <Fragment key={`${p.who} ${p.text}`}>
          {(mine.length > 0 || i > 0) && ' · '}
          <PartWords p={p} />
        </Fragment>
      ))}
    </span>
  );
}

function PartWords({ p }: { p: Part }) {
  const nameOf = useNameOf();
  return (
    <>
      {p.who && `${nameOf(p.who)} · `}
      {p.text && `${p.text} `}
      <Linked text={p.tasks.map((id) => `T${id}`).join(', ')} />
    </>
  );
}

// A command's macOS permission windows in the Alerts popover: what is asked, by whom, where to answer, and the command.
import { useNameOf } from '@handline/app-data';
import type { MacAsk } from '@handline/client';
import { AppWindowMac } from 'lucide-react';
import { macAskTitle, useAnswerWhere } from '#src/chat/macAsk.ts';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Ago } from '#src/ui/Ago.tsx';

/** A click opens the agent's chat; with no agent known it is only read. */
export function MacAlertRow({ m, onOpened }: { m: MacAsk; onOpened: () => void }) {
  const open = useOpenable(m.agent && chatOf(m.agent), { onOpen: onOpened });
  const look = 'flex w-full gap-2.5 px-2 py-1.5 text-left';
  if (!m.agent)
    return (
      <div className={look}>
        <Words m={m} />
      </div>
    );
  return (
    <button type="button" {...open} className={`${look} rounded-md hover:bg-hover/30`}>
      <Words m={m} />
    </button>
  );
}

function Words({ m }: { m: MacAsk }) {
  const nameOf = useNameOf();
  const where = useAnswerWhere(m);
  const { title, names } = macAskTitle(m);
  return (
    <>
      <AppWindowMac size={16} aria-hidden className="mt-0.5 shrink-0 text-muted" />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex min-w-0 items-baseline gap-2">
          <span className="truncate text-fg">{title}</span>
          {m.agent && <span className="shrink-0 text-muted">{nameOf(m.agent)}</span>}
          <span className="ml-auto shrink-0 pl-3 text-xs text-muted tabular-nums">
            <Ago at={m.since} />
          </span>
        </span>
        <span className="line-clamp-2 text-xs break-words text-muted">{names ? `${names} · ${where}` : where}</span>
        {m.command && (
          <code className="truncate font-mono text-xs text-muted" title={m.command}>
            {m.command}
          </code>
        )}
      </span>
    </>
  );
}

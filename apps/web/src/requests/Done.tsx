// Requests' Done: the founder's requests that ended and that they have not opened, newest end first, under Your turn.
import { useEffect, useRef, useState } from 'react';
import type { EndedRequest } from '@handline/client';
import { Check, CheckCheck } from 'lucide-react';
import { useWrite } from '@handline/app-data';
import { InCluster } from '#src/connection/clusters.tsx';
import { EndedLine } from '#src/requests/EndedLine.tsx';
import { Section } from '#src/requests/Sections.tsx';
import { usePin } from '#src/requests/listPlace.tsx';
import { Button } from '#src/ui/Button.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';

/** A finished request and the cluster it is from ('' for this Mac's). */
export type EndedAt = { r: EndedRequest; cluster: string };
const keyOf = (x: EndedAt) => `${x.cluster}/${x.r.task}`;
const markOf = (key: string, at: string) => `${key}/${Date.parse(at)}`;

/** A row stays where it is while it is looked at: one opened leaves this list on the next load, not under the eye. */
export function useShownEnded(items: EndedAt[]): EndedAt[] {
  const [shown, setShown] = useState<EndedAt[]>(items);
  const [seenItems, setSeenItems] = useState(items);
  const same = items.length === seenItems.length && items.every((x, i) => x.r === seenItems[i]?.r);
  // New items arrive: rows that left them stay, marked opened, until the next load.
  if (!same) {
    setSeenItems(items);
    const keys = new Set(items.map(keyOf));
    const kept = shown.filter((x) => !keys.has(keyOf(x))).map((x) => ({ ...x, r: { ...x.r, unseen: false } }));
    setShown([...items, ...kept].sort((x, y) => Date.parse(y.r.at) - Date.parse(x.r.at)));
  }
  return shown;
}

export function Done({
  items,
  shows = () => true,
  painted,
  onPick,
  workspace,
}: {
  /** Every ended request: the rows kept in place while looked at are of this whole list, so the workspace filter never leaves a row of another workspace here. */
  items: EndedAt[];
  /** Which of them the workspace filter lets through. */
  shows?: (x: EndedAt) => boolean;
  painted: (cluster: string, task: number) => boolean;
  onPick?: (cluster: string, task: number) => void;
  workspace: string;
}) {
  const [cleared, setCleared] = useState<Set<string>>(() => new Set());
  const seen = useWrite('requests.seen_all');
  const arrow = usePin().arrows.done;
  const eligible = items.filter((x) => !x.cluster && x.r.unseen && shows(x));
  const marked = (x: EndedAt) => {
    const mark = markOf(keyOf(x), x.r.at);
    return cleared.has(mark);
  };
  const shown = useShownEnded(items).filter((x) => shows(x) && !marked(x));
  const offered = !arrow && (eligible.length > 0 || seen.isPending);
  // The question goes with its button: an arrow in its place, or nothing left unread.
  const asking = useRef<AbortController>(null);
  useEffect(() => () => asking.current?.abort(), [offered]);
  const markAll = async (anchor: HTMLElement) => {
    const count = eligible.length;
    asking.current = new AbortController();
    if (
      !(await confirmAt(anchor, {
        title: `Mark ${count} ${count === 1 ? 'request' : 'requests'} read?`,
        message: 'They move to Decided',
        confirmText: 'Mark all read',
        icon: <CheckCheck size={14} />,
        signal: asking.current.signal,
      }))
    )
      return;
    try {
      // Exactly what the call marked leaves: one that ended while the question was up goes too, a newer unread end stays.
      const { marked = [] } = await seen.mutateAsync(workspace ? { workspace } : {});
      setCleared((old) => new Set([...old, ...marked.map((x) => markOf(`/${x.task}`, x.at))]));
    } catch {
      // The shared write reports the failure.
    }
  };
  return (
    <Section
      title="Done"
      pin="done"
      icon={<Check size={14} aria-hidden className="shrink-0 text-success" />}
      rows={shown.flatMap((x) => (x.cluster ? [] : [{ key: `done:${x.r.task}`, scope: 'done' as const, task: x.r.task }]))}
      count={items.filter(shows).length}
      empty=""
      action={
        offered && (
          <Button
            size="sm"
            variant="ghost"
            icon={<CheckCheck size={14} />}
            busy={seen.isPending}
            onClick={(e) => void markAll(e.currentTarget)}
          >
            Mark all read
          </Button>
        )
      }
    >
      {shown.map((x) => (
        <InCluster key={keyOf(x)} id={x.cluster}>
          <EndedLine
            r={x.r}
            chosen={painted(x.cluster, x.r.task)}
            fresh={x.r.unseen}
            onPick={onPick && (() => onPick(x.cluster, x.r.task))}
            pickable={!x.cluster}
          />
        </InCluster>
      ))}
    </Section>
  );
}

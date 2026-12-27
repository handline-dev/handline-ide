// Requests' Done: the founder's requests that ended and that they have not opened, newest end first, under Your turn.
import { useState } from 'react';
import type { EndedRequest } from '@handline/client';
import { Check } from 'lucide-react';
import { InCluster } from '#src/connection/clusters.tsx';
import { EndedLine } from '#src/requests/EndedLine.tsx';
import { Section } from '#src/requests/Sections.tsx';

/** A finished request and the cluster it is from ('' for this Mac's). */
export type EndedAt = { r: EndedRequest; cluster: string };
const keyOf = (x: EndedAt) => `${x.cluster}/${x.r.task}`;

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
}: {
  /** Every ended request: the rows kept in place while looked at are of this whole list, so the workspace filter never leaves a row of another workspace here. */
  items: EndedAt[];
  /** Which of them the workspace filter lets through. */
  shows?: (x: EndedAt) => boolean;
  painted: (cluster: string, task: number) => boolean;
  onPick?: (cluster: string, task: number) => void;
}) {
  const shown = useShownEnded(items).filter(shows);
  return (
    <Section
      title="Done"
      pin="done"
      icon={<Check size={14} aria-hidden className="shrink-0 text-success" />}
      rows={shown.flatMap((x) => (x.cluster ? [] : [{ key: `done:${x.r.task}`, scope: 'done' as const, task: x.r.task }]))}
      count={items.filter(shows).length}
      empty=""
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

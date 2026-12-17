// A workspace dragged by its name over the other sections of the sidebar: which section is carried, and where it would land.
import { useState, type DragEvent } from 'react';
import type { DropOptions } from '#src/ui/dropTarget.tsx';

export type Placing = {
  /** The section is the one being dragged. */
  carried: boolean;
  /** The section's edge the dragged one would land at. */
  line: 'top' | 'bottom' | null;
  onPick: () => void;
  onEnd: () => void;
  drop: DropOptions;
};

/** `shown`: the keys of the sections in sight; `all`: every workspace's, in the person's order. `onMove` hears the new order of all. */
export function useWorkspaceDrag(shown: string[], all: string[], onMove: (keys: string[]) => void): (key: string) => Placing {
  const [carried, setCarried] = useState<string | null>(null);
  /** `next`: the section it would land before, null for the end. `over`: the one under the pointer. */
  const [spot, setSpot] = useState<{ over: string; next: string | null } | null>(null);
  const after = (key: string) => shown[shown.indexOf(key) + 1] ?? null;
  const end = () => {
    setCarried(null);
    setSpot(null);
  };
  // A section gone mid-drag (its workspace deleted) gives no dragend.
  if (carried !== null && !shown.includes(carried)) end();
  return (key) => ({
    carried: carried === key,
    line: spot?.next === key ? 'top' : spot?.next === null && after(key) === null ? 'bottom' : null,
    onPick: () => setCarried(key),
    onEnd: end,
    drop: {
      accepts: () => carried !== null,
      onOver: (e: DragEvent) => {
        if (carried === null) return;
        const r = e.currentTarget.getBoundingClientRect();
        const next = e.clientY < r.top + r.height / 2 ? key : after(key);
        const stays = next === carried || next === after(carried);
        setSpot((s) => (stays ? null : s?.over === key && s.next === next ? s : { over: key, next }));
      },
      onLeave: () => setSpot((s) => (s?.over === key ? null : s)),
      onDrop: () => {
        if (carried !== null && spot) onMove(moveBefore(all, carried, spot.next));
        end();
      },
    },
  });
}

/** The list with `key` moved to stand before `next`, or last when it is null or gone. */
export function moveBefore(list: readonly string[], key: string, next: string | null): string[] {
  const rest = list.filter((k) => k !== key);
  const at = next === null ? -1 : rest.indexOf(next);
  const i = at < 0 ? rest.length : at;
  return [...rest.slice(0, i), key, ...rest.slice(i)];
}

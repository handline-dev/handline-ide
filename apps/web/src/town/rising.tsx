// A building new to the town goes up in a puff of dust where it now stands. Which buildings the town has shown is kept for the session,
// so one added while the town was away rises when it is next shown; the first city shown rises nothing.
import { useEffect } from 'react';
import { motion, useReducedMotion } from 'framer-motion';
import { createStore } from '#src/persist/store.ts';
import type { Box } from '#src/town/people.ts';
import { DUST } from '#src/town/palette.ts';
import { splitSpace } from '#src/connection/clusters.tsx';

/** How long a building takes to go up. */
export const RISE_MS = 900;
/** Where along a building's front the puffs rise, as parts of its width. */
const PUFFS = [0.08, 0.3, 0.52, 0.74, 0.94];

/** The buildings going up now, each with when it began. */
const rising = createStore<ReadonlyMap<string, number>>(new Map());
let shown: ReadonlySet<string> | null = null;

/** Notes the buildings the city shows (`keys`); this cluster's it has not shown before go up, not another's coming into sight once
 *  read. Which are going up now. */
export function useRising(keys: readonly string[]): ReadonlyMap<string, number> {
  const line = keys.filter((k) => !splitSpace(k).cluster).join('\n');
  useEffect(() => {
    const now = line.split('\n');
    const fresh = shown ? now.filter((k) => !shown?.has(k)) : [];
    shown = new Set([...(shown ?? []), ...now]);
    if (!fresh.length) return;
    const at = Date.now();
    rising.set(new Map([...rising.get(), ...fresh.map((k) => [k, at] as const)]));
    setTimeout(() => rising.set(new Map([...rising.get()].filter(([k]) => !fresh.includes(k)))), RISE_MS);
  }, [line]);
  return rising.useValue();
}

/** How long until the building `key` is up: none for one not going up. */
export function riseLeft(key: string): number {
  const at = rising.get().get(key);
  return at === undefined ? 0 : Math.max(0, at + RISE_MS - Date.now());
}

/** The dust round the foot of a building going up, over its `box` in the picture. */
export function Dust({ box }: { box: Box }) {
  const still = useReducedMotion();
  if (still) return null;
  const [foot, r] = [box.y + box.h, box.w * 0.16];
  return (
    <g className="pointer-events-none">
      {PUFFS.map((along, i) => (
        <motion.circle
          key={along}
          cx={box.x + box.w * along}
          fill={DUST}
          initial={{ r: r * 0.4, cy: foot, opacity: 0.95 }}
          animate={{ r: r * (1.3 + (i % 2) * 0.5), cy: foot - r * 1.2, opacity: 0 }}
          transition={{ duration: RISE_MS / 1000, delay: i * 0.04, ease: 'easeOut' }}
        />
      ))}
    </g>
  );
}

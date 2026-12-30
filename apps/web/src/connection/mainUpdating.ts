// The main computer's update while the link to it is gone: the app keeps the last node.status it read, so it still knows the main
// computer was updating. That stands for five minutes after the daemon was last heard; after that the link is plainly lost.
import { useSelected } from '@handline/app-react';
import { useEffect, useState } from 'react';
import { useDevices } from '#src/settings/data/devices.ts';

const GRACE_MS = 5 * 60_000;

/** The main computer's name while it updates and has not been silent for five minutes; null otherwise. */
export function useMainUpdating(): { name: string; heardAt: number | null } | null {
  const lost = useSelected((s) => s.lost);
  // Read only while lost: it moves with every message, and each would draw the caller again.
  const heardAt = useSelected((s) => (s.lost ? s.heardAt : null)) ?? null;
  const main = useDevices().rows.find((r) => r.master);
  const [now, setNow] = useState(() => Date.now());
  const left = heardAt === null ? 0 : heardAt + GRACE_MS - now;
  useEffect(() => {
    if (!lost || left <= 0) return;
    const timer = setTimeout(() => setNow(Date.now()), left + 50);
    return () => clearTimeout(timer);
  }, [lost, left]);
  if (!lost || !main?.node?.updating || left <= 0) return null;
  return { name: main.name, heardAt };
}

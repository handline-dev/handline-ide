// The asks to share a team member's Mac, as Requests and the ask's own screen show them.
import type { Device } from '@handline/client';

export const SHARE_ROW = 'share_ask:';
export const shareKey = (device: string) => `${SHARE_ROW}${device}`;

/** An answered ask, which only its device's row still tells. */
export type ShareEnd = { device: string; name: string; person: string | null; approved: boolean; by: string; at: string };

/** How the last ask about `d` was answered; null while it waits, or when none was made. */
export function shareEnd(d: Device): ShareEnd | null {
  const asked = d.share_approval;
  if (!asked || asked.state === 'waiting') return null;
  return { device: d.id, name: d.name, person: d.person ?? null, approved: asked.state === 'approved', by: asked.by, at: asked.at };
}

const DAY_MS = 24 * 60 * 60_000;

/** The asks answered in the day before `now`, newest first. An approval by the Mac's own person is left out: an owner's press of Share
 *  is kept as one, with nothing asked. */
export const sharesDecided = (devices: Device[], now: number): ShareEnd[] =>
  devices
    .flatMap((d) => shareEnd(d) ?? [])
    .filter((e) => Date.parse(e.at) > now - DAY_MS && !(e.approved && e.by === e.person))
    .sort((a, b) => Date.parse(b.at) - Date.parse(a.at));

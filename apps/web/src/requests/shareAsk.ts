// An owner's ask to share a device, as a Requests row: its key, and opening Requests at it.
import { openOnScreen } from '#src/layout/openTab.tsx';
import { requestsOf } from '#src/layout/address.ts';
import { closeSettings } from '#src/settings/open.ts';

export const shareKey = (device: string) => `share:${device}`;

export function openShareAsk(device: string): void {
  closeSettings();
  const at = requestsOf(shareKey(device));
  openOnScreen(at);
}

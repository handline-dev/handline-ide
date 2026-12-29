// What the limit on this Mac holds back and how to lift it: a direct line lifts the relay's, the setting lifts cellular data's.
/* eslint-disable handline/copy -- the owner-approved words */
import { Globe, Wifi, type LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { openSettings } from '#src/settings/open.ts';
import type { Limit } from '#src/sidebar/limit.ts';
import { Button } from '#src/ui/Button.tsx';
import { OutLink } from '#src/ui/OutLink.tsx';

const PAGE = 'https://handline.dev/connection';
const NETWORK = { cellular: "This Mac is on a phone's hotspot.", low_data: 'This Wi-Fi is set to Low Data Mode.' } as const;
const OFF = {
  cellular: 'Its limit is off, so commits and copies use cellular data too.',
  low_data: 'Its limit is off, so commits and copies use this Wi-Fi too.',
} as const;

/** What waits now; with the limit off and no relay, what the metered network carries instead. */
function lead({ relayed, metered, capped, shared, pages }: Limit): string {
  const waits = shared ? 'Commits and copies wait.' : 'Commits made here wait.';
  if (relayed) return `${pages ? "Live screens don't open." : "Live screens, agent pages and ports don't open."} ${waits}`;
  if (!metered) return '';
  return `${NETWORK[metered]} ${capped ? waits : OFF[metered]}`;
}

function Item({ icon: Icon, note, children }: { icon: LucideIcon; note: string; children: ReactNode }) {
  return (
    <div className="flex items-start gap-2">
      <Icon size={14} className="mt-0.5 shrink-0 text-muted" />
      <span className="flex min-w-0 flex-col">
        <span className="font-medium text-fg">{children}</span>
        <span className="text-xs text-muted">{note}</span>
      </span>
    </div>
  );
}

function DirectLine({ main }: { main: string }) {
  return (
    <div className="flex flex-col gap-3">
      <p className="text-xs font-medium text-muted">Get a direct line</p>
      <Item icon={Wifi} note={`Join the Wi-Fi ${main} is on`}>
        Same Wi-Fi
      </Item>
      <Item icon={Globe} note="Same account on both devices">
        Tailscale
      </Item>
    </div>
  );
}

function Foot({ limit, close }: { limit: Limit; close: () => void }) {
  const change = () => {
    close();
    openSettings({ section: 'devices', device: limit.node, setting: 'cellular_limit' });
  };
  return (
    <div className="flex items-center justify-between gap-3">
      <OutLink href={PAGE}>Learn more</OutLink>
      {!limit.relayed && <Button onClick={change}>Change in Settings</Button>}
    </div>
  );
}

export function LimitGuide({ limit, close }: { limit: Limit; close: () => void }) {
  return (
    <div className="flex w-88 flex-col gap-3 whitespace-normal p-1">
      <div className="flex flex-col gap-1">
        <p className="font-semibold text-fg">{limit.mark}</p>
        <p className="text-muted">{lead(limit)}</p>
      </div>
      {limit.relayed && <DirectLine main={limit.main} />}
      <Foot limit={limit} close={close} />
    </div>
  );
}

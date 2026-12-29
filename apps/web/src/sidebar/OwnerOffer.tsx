// The update popover when a press here updates more than this Mac's own app: what one press does, in words.
import { Check, RefreshCw, TriangleAlert } from 'lucide-react';
import { tooOld, type DeviceRow } from '#src/settings/data/devices.ts';
import type { OwnerOffer } from '#src/settings/data/ownerUpdate.ts';
import { useShellInstalled } from '#src/shell-values.ts';
import { Button } from '#src/ui/Button.tsx';
import { OutLink } from '#src/ui/OutLink.tsx';

const called = (r: DeviceRow) => (r.here ? 'This Mac' : r.name);

/** "Updates this Mac", "Updates your 2 devices": those that take it now. */
function reach(machines: DeviceRow[]): string {
  const now = machines.filter((r) => r.online);
  const [one] = now;
  if (now.length > 1 || !one) return `Updates your ${now.length} devices`;
  return `Updates ${one.here ? 'this Mac' : one.name}`;
}

export function OwnerOfferPanel({ offer, press }: { offer: OwnerOffer; press: () => void }) {
  const repo = useShellInstalled()?.repo;
  const old = offer.machines.find(tooOld);
  const lines = [reach(offer.machines), ...offer.machines.filter((r) => !r.online).map((r) => `${r.name} updates when it is back online`)]; // copy-ok: the agreed line
  return (
    <div className="flex w-80 flex-col gap-2.5 p-1">
      <h2 className="text-base font-semibold">Update to {offer.version}</h2>
      <Line>Agents keep running through the update</Line>
      {old && (
        <p className="flex items-center gap-1.5 text-sm text-warning-text">
          <TriangleAlert size={14} className="shrink-0" />
          {called(old)} is too old for new tasks
        </p>
      )}
      {lines.map((line) => (
        <Line key={line}>{line}</Line>
      ))}
      {repo && <OutLink href={`https://github.com/${repo}/releases/tag/v${offer.version}`}>What changed</OutLink>}
      <Button variant="primary" icon={<RefreshCw />} onClick={press}>
        Update
      </Button>
    </div>
  );
}

function Line({ children }: { children: string }) {
  return (
    <p className="flex items-center gap-1.5 text-sm text-muted">
      <Check size={14} className="shrink-0" />
      {children}
    </p>
  );
}

// The update popover on an owner's machine that is not the main computer: the machines one press updates, the main computer first.
import { Check, RefreshCw } from 'lucide-react';
import type { OwnerOffer } from '#src/settings/data/ownerUpdate.ts';
import { useShellInstalled } from '#src/shell-values.ts';
import { KindMark, MachineLine } from '#src/sidebar/UpdateSteps.tsx';
import { Button } from '#src/ui/Button.tsx';
import { OutLink } from '#src/ui/OutLink.tsx';

export function OwnerOfferPanel({ offer, press }: { offer: OwnerOffer; press: () => void }) {
  const repo = useShellInstalled()?.repo;
  return (
    <div className="flex w-72 flex-col gap-2.5 p-1">
      <h2 className="text-base font-semibold">Update to {offer.version}</h2>
      <p className="flex items-center gap-1.5 text-sm text-muted">
        <Check size={14} className="shrink-0" />
        Agents keep running through the update
      </p>
      <ol className="flex flex-col gap-1.5 border-y border-border py-2.5 text-sm">
        {offer.machines.map((r) => (
          <MachineLine
            key={r.id}
            m={{ name: r.name, here: r.here, main: r.master, wait: r.master ? undefined : r.online ? 'main' : 'offline' }}
            muted={!r.online}
            icon={<KindMark kind={r.kind} />}
          />
        ))}
      </ol>
      {repo && <OutLink href={`https://github.com/${repo}/releases/tag/v${offer.version}`}>What changed</OutLink>}
      <Button variant="primary" icon={<RefreshCw />} onClick={press}>
        Update
      </Button>
    </div>
  );
}

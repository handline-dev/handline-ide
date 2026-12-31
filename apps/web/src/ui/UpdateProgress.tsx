// How far an update is: a filled button with its percent where a device has its own line, a ring with the word where one mark stands for it.
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { Ring } from '#src/ui/Ring.tsx';

/** One device's update as the filled button, the same size in every state: Next while it waits its turn, Updating with its percent
 * over the fill, Restarting on a full one. A device that is done draws nothing. */
export function UpdateBar({ share = 0, wait = false, restarting = false }: { share?: number; wait?: boolean; restarting?: boolean }) {
  const word = wait ? 'Next' : restarting ? 'Restarting' : `Updating ${Math.round(share * 100)}%`;
  return (
    <Button
      progress={wait ? 0 : restarting ? 1 : share}
      icon={wait ? undefined : <Spinner />}
      aria-live="polite"
      className={`w-36 min-w-0 shrink! gap-1.5! px-2! ${wait ? 'text-muted!' : ''}`}
    >
      <span className="truncate tabular-nums">{word}</span>
    </Button>
  );
}

/** The ring with Updating beside it. */
export function UpdateRing({ share }: { share: number | undefined }) {
  return (
    <span className="flex items-center gap-1.5" aria-live="polite">
      <Ring value={share ?? 0} faint={share === undefined ? 1 : 0} tone="accent" />
      Updating
    </span>
  );
}

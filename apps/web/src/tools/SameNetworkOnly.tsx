import { Network } from 'lucide-react';

/** In place of a live screen or a web page on a machine reached over the relay, which neither crosses. */
export function SameNetworkOnly() {
  return (
    <span className="flex flex-col items-center gap-2 text-sm text-muted">
      <Network size={20} aria-hidden />
      Same network only
    </span>
  );
}

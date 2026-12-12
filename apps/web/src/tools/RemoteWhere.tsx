// Where an agent's page that shows here as pictures runs, and that it is a remote view: muted, at the browser bar's right end.
import { Laptop } from 'lucide-react';

export function RemoteWhere({ machine }: { machine: string }) {
  const line = `Remote view · choppier than on ${machine}`;
  return (
    <span
      title={line}
      aria-label={line}
      role="img"
      className="ml-1 flex max-w-1/3 shrink-0 items-center gap-1.5 border-l border-border pr-2 pl-3 text-sm text-muted"
    >
      <Laptop size={14} aria-hidden className="shrink-0" />
      <span className="truncate">{machine}</span>
      <span className="shrink-0">· Remote</span>
    </span>
  );
}

// The secrets a run's command gets in its environment, by name: one line under the command, nothing when it gets none.
import { KeyRound } from 'lucide-react';

export function RunSecrets({ names, className = '' }: { names?: string[]; className?: string }) {
  if (!names?.length) return null;
  return (
    <div aria-label="Secrets it gets" className={`flex flex-wrap items-center gap-1.5 ${className}`}>
      <KeyRound size={14} className="shrink-0 text-muted" />
      {names.map((n) => (
        <code key={n} className="rounded border border-border px-1.5 py-0.5 font-mono text-xs text-fg">
          {n}
        </code>
      ))}
    </div>
  );
}

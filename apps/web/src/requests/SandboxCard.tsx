// A sandbox ask as the Mac capture ask draws it: a shield, what is asked for in a few words, why, and the numbered answers.
import type { Proposal } from '@handline/client';
import { Globe, ShieldAlert } from 'lucide-react';
import { Refs } from '#src/ui/refs.tsx';
import { SandboxChoices, sandboxWords } from '#src/requests/SandboxChoices.tsx';

export function SandboxCard({
  p,
  onRefused,
}: {
  p: Proposal & { sandbox: NonNullable<Proposal['sandbox']> };
  onRefused?: (line: string | null) => void;
}) {
  const { verb, value } = sandboxWords(p.sandbox);
  return (
    <div className="flex flex-col gap-3 rounded-lg border border-border p-3 text-sm">
      <div className="flex gap-2.5">
        <ShieldAlert size={16} className="mt-0.5 shrink-0 text-warning-text" />
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <p className="flex flex-wrap items-center gap-x-1.5 text-fg">
            {verb}
            {p.sandbox.kind === 'host' && <Globe size={14} className="text-muted" aria-hidden />}
            {value && <code className="font-mono">{value}</code>}
          </p>
          {p.reason && (
            <p className="text-muted">
              <Refs text={p.reason} />
            </p>
          )}
        </div>
      </div>
      <SandboxChoices p={p} onRefused={onRefused} />
    </div>
  );
}

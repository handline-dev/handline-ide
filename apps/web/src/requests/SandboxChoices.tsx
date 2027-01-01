// A sandbox ask's answers, drawn like the Mac capture ask's: numbered rows, the number key choosing one.
import { useProposalAnswer } from '@handline/app-data';
import type { Proposal } from '@handline/client';
import { useState } from 'react';
import { useLost } from '#src/connection/lost.ts';
import { PermissionChoices } from '#src/chat/PermissionChoices.tsx';
import { toast } from '#src/ui/toast.tsx';

type Sandbox = NonNullable<Proposal['sandbox']>;

/** What the entry lets the agent do, in a few words: the host it may reach, the command it may run outside, the folder it may write. */
export function sandboxWords({ kind, value }: Sandbox): { verb: string; value: string } {
  if (kind === 'host') return { verb: 'Reach', value };
  if (kind === 'write') return { verb: 'Write', value };
  if (kind === 'command') return { verb: 'Run outside the sandbox', value };
  return { verb: 'Go tools: macOS certificate check', value: '' };
}

/** Allow once, Always allow it for every agent of the workspace, or Don't allow. `onRefused`: said in the pane that draws it. */
export function SandboxChoices({ p, onRefused }: { p: Proposal & { sandbox: Sandbox }; onRefused?: (line: string | null) => void }) {
  const { asked, answer, changed } = useProposalAnswer(p.id, p.kind, { inline: !!onRefused });
  const lost = useLost();
  const [pressed, setPressed] = useState<string | null>(null);
  const { value } = sandboxWords(p.sandbox);
  const what = value || 'this';
  const choices = [
    { key: 'once', label: 'Allow once' },
    { key: 'always', label: `Always allow ${what}, for all agents` },
    { key: 'deny', label: "Don't allow" },
  ];
  const pick = async (key: string) => {
    onRefused?.(null);
    setPressed(key);
    const r = key === 'deny' ? await answer('reject') : await answer('approve', { grant: key === 'always' ? 'always' : 'once' });
    setPressed(null);
    if (r.end === 'changed') toast('Proposal changed · open it first', { tone: 'warning' });
    else if (r.end === 'refused' && r.said && !r.told)
      (onRefused ?? ((line) => toast(`Did not answer: ${line}`, { tone: 'warning' })))(r.said);
  };
  return (
    <PermissionChoices
      choices={choices}
      busy={(key) => !!asked && pressed === key}
      locked={lost || !!asked || changed}
      pick={(key) => void pick(key)}
    />
  );
}

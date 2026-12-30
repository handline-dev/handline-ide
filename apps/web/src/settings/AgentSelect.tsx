// The drop-down of a workspace rule that names agents (Merged by, Screen checked by): names, never keys, with the empty choice always
// there to go back to.
import { useNameOf } from '@handline/app-data';
import { Select } from '#src/ui/Field.tsx';

/** The empty choice's word: nobody picked to merge still merges; nobody picked to check the screen means no check. */
const EMPTY: Record<string, string> = { land_by: 'Automatic' };

/** The line under Merged by, by how many agents are kept. */
export function landNote(value: unknown): string {
  const kept = value ? String(value).split(',').length : 0;
  if (kept === 0) return 'Agents open pull requests, unless the repository says otherwise'; // copy-ok: over six words, and it needs them
  return kept === 1 ? 'Only this agent merges' : 'Each merges its own repository';
}

export function AgentSelect({
  s,
  workspace,
  agents,
  busy,
  pick,
}: {
  s: { key: string; label: string; value?: unknown };
  workspace?: string;
  agents: string[];
  busy: boolean;
  pick: (value: string) => void;
}) {
  const nameOf = useNameOf(workspace);
  const now = s.value ? String(s.value) : '';
  // A kept pair is one value of its own; picking one agent replaces it.
  const kept = now && !agents.includes(now) ? [now] : [];
  return (
    <Select aria-label={s.label} wrap="w-60" value={now} disabled={busy} onChange={(e) => pick(e.target.value)}>
      {['', ...kept, ...agents].map((v) => (
        <option key={v} value={v}>
          {v ? v.split(',').map(nameOf).join(', ') : (EMPTY[s.key] ?? 'None')}
        </option>
      ))}
    </Select>
  );
}

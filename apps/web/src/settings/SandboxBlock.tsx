// Settings › Agents › one agent: its sandbox switch and what the sandbox lets it do, one removable row per sandbox_allow entry.
import { useAgentDetail } from '@handline/app-data';
import { FolderPen, Globe, ShieldCheck, SquareTerminal, X, type LucideIcon } from 'lucide-react';
import { allowancesOf, day } from '@handline/app-core/shared';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { Toggle } from '#src/ui/Toggle.tsx';

/** Each kind's icon and word; the certificate entry reads as a sentence and needs no word. */
type Allowance = ReturnType<typeof allowancesOf>[number];

const KIND: Record<Allowance['kind'], { icon: LucideIcon; word: string }> = {
  host: { icon: Globe, word: 'May reach' },
  command: { icon: SquareTerminal, word: 'Runs outside the sandbox' },
  write: { icon: FolderPen, word: 'May write' },
  cert: { icon: ShieldCheck, word: '' },
};

const words = (a: Allowance) => (a.kind === 'cert' ? 'Go tools: macOS certificate check' : a.value);

/** Its sandbox switch, then what the sandbox lets it do beyond package registries, each row's x removing it. */
export function Sandbox({ agent }: { agent: string }) {
  const settings = useAgentDetail(agent).data?.settings;
  const set = useSetOne(agent);
  if (!settings) return null;
  const on = settings.sandbox === 'on';
  const text = settings.sandbox_allow ?? '';
  const allowed = allowancesOf(text);
  const remove = (a: Allowance) =>
    void set.setAsync('sandbox_allow', a.rest, { agent }).catch((e: unknown) => toastFailed('Did not remove', e));
  return (
    <Section title="Sandbox">
      <Row
        label="Run in a sandbox"
        end={<Toggle label="Run in a sandbox" on={on} disabled={set.isPending} onChange={(v) => set.set('sandbox', v, { agent })} />}
      >
        {on && !allowed.length && <span className="text-muted">Package registries only</span>}
      </Row>
      {allowed.length > 0 && (
        <ul className={`-mx-2 flex flex-col border-t border-border ${on ? '' : 'opacity-60'}`}>
          {allowed.map((a) => {
            const { icon: Icon, word } = KIND[a.kind];
            return (
              <li key={a.line} className="flex items-center gap-3 border-t border-border px-2 py-2 first:border-t-0">
                <Icon size={14} className="shrink-0 text-muted" aria-hidden />
                {a.kind === 'cert' ? (
                  <span className="min-w-0 truncate text-sm text-fg">{words(a)}</span>
                ) : (
                  <code className="min-w-0 truncate font-mono text-sm text-fg">{words(a)}</code>
                )}
                {word && <span className="shrink-0 text-xs text-muted">{word}</span>}
                <span className="shrink-0 text-xs text-muted">allowed {day(`${a.day}T00:00`)}</span>
                <IconButton label={`Stop allowing ${words(a)}`} disabled={set.isPending} onClick={() => remove(a)}>
                  <X size={14} />
                </IconButton>
                <span className="flex-1" />
              </li>
            );
          })}
        </ul>
      )}
    </Section>
  );
}

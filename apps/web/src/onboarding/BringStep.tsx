// Bring your setup: what the person's own Claude Code and Codex folders hold, one line per kind with its count, opened to its names;
// Bring copies the ticked ones into Handline and leaves their folders as they are.
import { useSetupScan, useWrite } from '@handline/app-data';
import { useKept } from '@handline/app-react';
import type { Methods } from '@handline/client';
import { ChevronRight, Download, KeyRound } from 'lucide-react';
import { useState } from 'react';
import { StepView, useStepNav } from '#src/onboarding/StepView.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';

type Kind = Methods['setup.scan']['result']['kinds'][number];
type Item = Kind['items'][number];

const LABEL: Record<Kind['kind'], string> = {
  instructions: 'Instructions',
  skills: 'Skills',
  commands: 'Commands',
  subagents: 'Subagents',
  plugins: 'Plugins',
  permissions: 'Allow and deny rules',
  mcp_servers: 'MCP servers',
  hooks: 'Hooks',
};

/** The ids ticked to begin with: what the scan ticks, never a same-name skip. */
export const firstTicked = (kinds: Kind[]) => kinds.flatMap((k) => k.items.filter((i) => i.ticked && !i.same_name).map((i) => i.id));

export function BringStep({ onPass }: { onPass: () => void }) {
  const nav = useStepNav();
  const scan = useSetupScan();
  const bring = useWrite('setup.bring');
  const setting = useWrite('setting.set');
  const kinds = scan.data?.kinds ?? [];
  const [picked, setPicked] = useKept<string[] | null>('onboarding:bring', null);
  const [asks, setAsks] = useKept<boolean | null>('onboarding:asks', null);
  const ticked = new Set(picked ?? firstTicked(kinds));
  const recent = asks ?? scan.data?.recent_asks ?? true;
  const pick = (ids: string[], on: boolean) => {
    const next = new Set(ticked);
    for (const id of ids) {
      if (on) next.add(id);
      else next.delete(id);
    }
    setPicked([...next]);
  };
  const pass = () => {
    onPass();
    nav.next();
  };
  const go = async () => {
    try {
      if (scan.data && recent !== scan.data.recent_asks) await setting.mutateAsync({ key: 'recent_asks', value: recent });
      if (ticked.size) await bring.mutateAsync({ items: [...ticked] });
      pass();
    } catch (e) {
      toastFailed('Not brought', e);
    }
  };
  return (
    <StepView
      title="Import from Claude Code / Codex"
      skip={pass}
      primary={{
        label: 'Bring',
        icon: <Download />,
        busy: bring.isPending || setting.isPending,
        disabled: !scan.data,
        onClick: () => void go(),
      }}
    >
      <div className="flex items-center justify-between border-b border-border pb-2 text-xs text-muted">
        <span className="font-mono">~/.claude · ~/.codex</span>
        <span>Copied · your folders unchanged</span>
      </div>
      {scan.isLoading && <Spinner size={16} className="text-muted" />}
      <ul className="flex flex-col">
        {kinds.map((k) => (
          <KindRow key={k.kind} kind={k} ticked={ticked} pick={pick} />
        ))}
        <li className="flex items-center gap-3 py-2">
          <input
            type="checkbox"
            aria-label="Recent asks"
            checked={recent}
            onChange={() => setAsks(!recent)}
            className="size-4 shrink-0 accent-accent"
          />
          <span className="flex-1 text-fg">Recent asks</span>
          <span className="text-xs text-muted">first lines, 20 per folder</span>
        </li>
      </ul>
    </StepView>
  );
}

function KindRow({ kind, ticked, pick }: { kind: Kind; ticked: Set<string>; pick: (ids: string[], on: boolean) => void }) {
  const [open, setOpen] = useState(false);
  const can = kind.items.filter((i) => !i.same_name);
  const on = can.filter((i) => ticked.has(i.id)).length;
  const skipped = kind.items.length - can.length;
  const note = kind.kind === 'hooks' ? 'Runs on every agent turn' : skipped ? `${skipped} same name, skipped` : '';
  const all = on === can.length && on > 0;
  const keep = useKeepPlace(open);
  const tickAll = () =>
    pick(
      can.map((i) => i.id),
      !all,
    );
  const aside =
    kind.kind === 'instructions'
      ? [...new Set(can.map((i) => i.name))].join(', ')
      : on > 0 && on < can.length
        ? `${on} of ${can.length}`
        : kind.count;
  return (
    <li className="flex flex-col border-b border-border">
      <div className="flex items-center gap-3 py-2">
        <input
          type="checkbox"
          aria-label={LABEL[kind.kind]}
          checked={all}
          ref={(el) => {
            if (el) el.indeterminate = on > 0 && !all;
          }}
          onChange={tickAll}
          className="size-4 shrink-0 accent-accent"
        />
        <button
          type="button"
          aria-expanded={open}
          {...keep}
          onClick={() => setOpen(!open)}
          className="flex min-w-0 flex-1 items-center gap-2 text-left"
        >
          <span className="shrink-0 text-fg">{LABEL[kind.kind]}</span>
          {note && <span className="truncate text-xs text-muted">{note}</span>}
          <span className="flex-1" />
          <span className="shrink-0 text-xs text-muted">{aside}</span>
          <ChevronRight size={14} className={`shrink-0 text-muted transition-transform ${open ? 'rotate-90' : ''}`} />
        </button>
      </div>
      {open && (
        <ul className="flex flex-col gap-1 pb-2 pl-7">
          {kind.items.map((i) => (
            <ItemRow key={i.id} item={i} on={ticked.has(i.id)} toggle={() => pick([i.id], !ticked.has(i.id))} />
          ))}
        </ul>
      )}
    </li>
  );
}

function ItemRow({ item, on, toggle }: { item: Item; on: boolean; toggle: () => void }) {
  return (
    <li className="flex items-center gap-2 text-xs">
      <input
        type="checkbox"
        aria-label={item.name}
        checked={on && !item.same_name}
        disabled={item.same_name}
        onChange={toggle}
        className="size-3.5 shrink-0 accent-accent"
      />
      <span className={`min-w-0 truncate ${item.same_name ? 'text-muted' : 'text-fg'}`}>{item.name}</span>
      {item.detail && <span className="min-w-0 truncate font-mono text-muted">{item.detail}</span>}
      {item.needs_key && (
        <span className="flex shrink-0 items-center gap-1 text-warning-text">
          <KeyRound size={12} />
          Needs key
        </span>
      )}
      {item.same_name && <span className="shrink-0 text-muted">Same name, skipped</span>}
    </li>
  );
}

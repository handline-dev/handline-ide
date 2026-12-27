// A person's own account_split: whether the daemon places their agents on the account with room (auto) or each stays on its account
// (manual, the default). Set in Settings and asked once in the Add account dialog when they get their second account.
import { useMe } from '@handline/app-react';
import { useAccounts, useRead } from '@handline/app-data';
import { Check, ExternalLink, Split, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import type { SettingValue } from '@handline/client';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { choicesOf } from '#src/settings/data/settingItem.ts';
import { Button } from '#src/ui/Button.tsx';
import { ModalFrame } from '#src/ui/modal.tsx';
import { StepPart } from '#src/ui/StepModal.tsx';
import { Toggle } from '#src/ui/Toggle.tsx';

// eslint-disable-next-line handline/copy -- the owner-approved words
const RISK = "At your own risk: check each provider's terms";
const TERMS = 'https://handline.dev/terms#4-agents-and-other-companies-tools';

type Split = SettingValue<'account_split'>;

/** The viewer's own account_split and its write; never anyone else's. Its name and choices come from its settings.list row, whose
 * choices are in order: the first places agents on the account with room (on), the second keeps each on its account (off). */
function usePlacement() {
  const me = useMe() ?? '';
  const list = useRead('settings.list', { person: me }, { enabled: !!me });
  const save = useSetOne();
  const row = list.data?.settings.find((s) => s.key === 'account_split');
  const [on, off] = choicesOf(row) as Split[];
  return {
    me,
    name: row?.label ?? '',
    ready: !!me && !!on && !!off,
    auto: row !== undefined && row.value === on,
    on,
    off,
    save,
    pick: (v: Split) => save.setAsync('account_split', v, { person: me }),
  };
}

/** The risk line under both: warning colour and triangle, then the provider terms link. */
export function Disclaimer() {
  return (
    <p className="flex flex-wrap items-center gap-x-1 text-xs">
      <span className="inline-flex items-center gap-1 font-medium text-warning-text">
        <TriangleAlert size={12} className="shrink-0" aria-hidden />
        {RISK}
      </span>
      <span className="inline-flex items-center gap-1">
        <span className="text-muted">·</span>
        <a className="inline-flex items-center gap-1 text-accent" href={TERMS} target="_blank" rel="noreferrer">
          Provider terms
          <ExternalLink size={11} aria-hidden />
        </a>
      </span>
    </p>
  );
}

/** Settings' row: the viewer's own switch, on for auto. */
export function PlacementSetting() {
  const p = usePlacement();
  return (
    <section className="flex items-center justify-between gap-6 px-4 py-3">
      <div className="flex min-w-0 flex-col gap-1">
        <h3 className="text-sm text-fg">{p.name}</h3>
        <Disclaimer />
      </div>
      <Toggle
        label={p.name}
        on={p.auto}
        disabled={!p.ready || p.save.isPending}
        onChange={(on) => p.save.set('account_split', on ? p.on : p.off, { person: p.me })}
      />
    </section>
  );
}

/** The one-time ask once a login of the viewer's second account ends: Turn on sets auto, Skip manual; either closes. */
export function PlacementAsk({
  title,
  account,
  close,
  embedded,
}: {
  title: string;
  account: string;
  close: () => void;
  embedded?: boolean;
}) {
  const p = usePlacement();
  const me = useMe();
  const accounts = useAccounts().data?.accounts ?? [];
  const added = accounts.find((a) => a.name === account);
  const mine = accounts.filter((a) => a.person?.key === me).map((a) => a.label);
  const [picked, setPicked] = useState<'on' | 'off' | null>(null); // not kept: the answer on its way, its button busy until the dialog closes
  const answer = (which: 'on' | 'off') => {
    const v = which === 'on' ? p.on : p.off;
    setPicked(which);
    p.pick(v).then(close, () => setPicked(null));
  };
  const footer = (
    <>
      <Button disabled={!p.ready || picked === 'on'} busy={picked === 'off'} onClick={() => answer('off')}>
        Skip
      </Button>
      <Button
        variant="primary"
        icon={<Check />}
        disabled={!p.ready || picked === 'off'}
        busy={picked === 'on'}
        onClick={() => answer('on')}
      >
        Turn on
      </Button>
    </>
  );
  const body = (
    <div className="flex flex-col gap-4">
      <p className="flex items-center gap-3 text-sm text-fg">
        <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-accent text-bg">
          <Check size={14} aria-hidden />
        </span>
        {added?.label ?? account} added
      </p>
      <div className="flex flex-col gap-2 border-t border-border pt-4">
        <h3 className="flex items-center gap-2 text-sm font-medium text-fg">
          <Split size={14} className="shrink-0 text-accent" aria-hidden />
          {p.name}
        </h3>
        <ul className="flex flex-col gap-0.5 pl-6 text-xs text-muted">
          <li>• {mine.join(' · ')}</li>
          {/* eslint-disable-next-line handline/copy -- the owner-approved words */}
          <li>• Off: each agent stays on its account</li>
        </ul>
        <Disclaimer />
      </div>
    </div>
  );
  if (embedded) return <StepPart footer={<div className="ml-auto flex gap-2">{footer}</div>}>{body}</StepPart>;
  return (
    <ModalFrame title={title} size="sm" footer={footer}>
      {body}
    </ModalFrame>
  );
}

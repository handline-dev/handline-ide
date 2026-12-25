/* eslint-disable handline/copy -- the owner-approved Settings design's words */
// Settings > Agent defaults: this week's spend, then the registry's settings an owner changes (surface) by group, as flat rows, then the
// owner's preferences. The rest are set through hl or an agent.
import { day, usd } from '@handline/app-core/shared';
import { useRead } from '@handline/app-data';
import { CircleDollarSign, Cpu, Eye, Shrink } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { RegistryRow, rowId, Section, type SettingItem } from '#src/settings/RegistryRow.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { ScreenCapture } from '#src/settings/ScreenCapture.tsx';
import { Lessons } from '#src/settings/AgentPage.tsx';
import { Secrets } from '#src/settings/AgentSecrets.tsx';
import { useMe } from '@handline/app-react';
import { ListLoading } from '#src/ui/Loading.tsx';
import { UsePolicy } from '#src/usage/UsePolicy.tsx';

const SERIES = ['bg-series-1', 'bg-series-2', 'bg-series-3', 'bg-series-4', 'bg-series-5', 'bg-series-6'];

/** How the page names a registry group and the rows of one that need a plain line. */
const GROUP: Record<string, { title: string; icon: ReactNode; about?: string }> = {
  'Runs on': { title: 'Runs on', icon: <Cpu size={16} /> },
  Review: { title: 'Before work lands', icon: <Eye size={16} />, about: 'Checks an agent must pass before its change goes to main' },
  Compaction: { title: 'Compaction', icon: <Shrink size={16} /> },
};
const WORDS: Record<string, { label: string; note: string }> = {
  review_required: {
    label: 'Another agent reviews it',
    note: "A task that changed code can't close until a second agent has read the change.",
  },
  summary_required: {
    label: 'A summary written for you',
    note: 'Work sent to land must say how it was, why it changed and how it is now, so you can check it in one read.',
  },
};

export const isAgentDefault = (s: SettingItem) => !!s.surface;

export function AgentDefaults({ lit, showCaptures }: { lit?: string; showCaptures: () => void }) {
  const listRead = useRead('settings.list', {});
  const list = listRead.data?.settings ?? [];
  const shown = useLit(lit);
  const me = useMe();
  const groups = [...new Set(list.filter(isAgentDefault).map((s) => s.group))];
  return (
    <SettingsPage
      keep="settings-agent-defaults"
      title="Agent defaults"
      about="What every agent starts with. A workspace or an agent can set its own."
    >
      <ThisWeek />
      <UsePolicy />
      {!listRead.data && <SettingsLoading />}
      {groups.map((g) => {
        const rows = list.filter((s) => s.group === g && isAgentDefault(s));
        if (!rows.length) return null;
        return (
          <Section key={g} title={GROUP[g]?.title ?? g} icon={GROUP[g]?.icon} about={GROUP[g]?.about}>
            {rows.map((s) => (
              <RegistryRow key={s.key} s={s} lit={shown === s.key} words={WORDS[s.key]} />
            ))}
          </Section>
        );
      })}
      <Secrets owner={{}} />
      <ScreenCapture show={showCaptures} />
      {me && <Lessons agent={me} founder />}
    </SettingsPage>
  );
}

/** Scrolls to the row Cmd-K named and lights it for a moment. */
function useLit(key: string | undefined) {
  const [on, setOn] = useState(key);
  const loaded = !!useRead('settings.list', {}).data;
  useEffect(() => {
    if (!key || !loaded) return;
    document.getElementById(rowId(key))?.scrollIntoView({ block: 'center' });
    const t = setTimeout(() => setOn(undefined), 1500);
    return () => clearTimeout(t);
  }, [key, loaded]);
  return on;
}

function ThisWeek() {
  const w = useRead('spend.week', {}).data;
  if (!w) return <SpendLoading />;
  return (
    <Section title="Spend" icon={<CircleDollarSign size={16} />}>
      <div className="flex flex-col gap-3 px-4 py-4">
        <div className="flex items-baseline gap-3">
          <span className="font-semibold tabular-nums text-fg">{usd(w.usd)}</span>
          <span className="text-sm text-muted">this week at list prices · {day(new Date(w.since * 1000).toISOString())} – today</span>
        </div>
        {w.by_model.length > 0 && (
          <>
            <div className="flex h-2 w-full overflow-hidden rounded-full bg-border">
              {w.by_model.map((m, i) => (
                <span key={m.model} className={SERIES[i % SERIES.length]} style={{ width: `${m.share * 100}%` }} />
              ))}
            </div>
            <div className="flex flex-wrap gap-x-5 gap-y-1 text-sm">
              {w.by_model.map((m, i) => (
                <span key={m.model} className="flex items-center gap-1.5 tabular-nums">
                  <span className={`size-2 rounded-full ${SERIES[i % SERIES.length]}`} />
                  <span className="text-fg">{m.model}</span>
                  <span className="text-fg">{Math.round(m.share * 100)}%</span>
                  <span className="text-muted">{usd(m.usd)}</span>
                </span>
              ))}
            </div>
          </>
        )}
      </div>
    </Section>
  );
}

/** The Spend card's size while it is read: the total line and the model bar, so the cards below stay put. */
function SpendLoading() {
  return (
    <Section title="Spend" icon={<CircleDollarSign size={16} />}>
      <div aria-busy="true" aria-label="Loading" className="flex animate-pulse flex-col gap-3 px-4 py-4 motion-reduce:animate-none">
        <div className="flex h-9 items-center">
          <span className="h-6 w-28 rounded-sm bg-border" />
        </div>
        <span className="h-2 w-full rounded-full bg-border" />
        <span className="h-5 w-2/3 rounded-sm bg-border/60" />
      </div>
    </Section>
  );
}

/** The registry groups' place while settings.list is read. */
function SettingsLoading() {
  return (
    <Section title="Settings" icon={<Cpu size={16} />}>
      <ListLoading rows={4} />
    </Section>
  );
}

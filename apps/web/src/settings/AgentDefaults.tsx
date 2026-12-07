// Settings > Agent defaults: this week's spend, then the registry's agent settings by group, as flat rows, then compaction and lessons.
import { APP_LOCALE } from '@handline/app-core/shared';
import { useRead } from '@handline/app-data';
import { CircleDollarSign } from 'lucide-react';
import { useEffect, useState } from 'react';
import { RegistryRow, Row, rowId, type SettingItem } from '#src/settings/RegistryRow.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { CompactionSettings, QuietSettings } from '#src/settings/Compaction.tsx';
import { Lessons } from '#src/settings/AgentPage.tsx';
import { useMe } from '@handline/app-react';

/** The registry's groups shown here, in order. */
const GROUPS = ['Cost', 'Review', 'Screen capture', 'Claude Code'];
/** What a value means, said after it. */
const AFTER: Record<string, string> = { context_k: 'k tokens, then a fresh session' };
const SERIES = ['bg-series-1', 'bg-series-2', 'bg-series-3', 'bg-series-4', 'bg-series-5', 'bg-series-6'];

export const isAgentDefault = (s: SettingItem) => GROUPS.includes(s.group);

export function AgentDefaults({ lit, showCaptures }: { lit?: string; showCaptures: () => void }) {
  const list = useRead('settings.list', {}).data?.settings ?? [];
  const models = useRead('agent.options', {}).data?.models;
  const shown = useLit(lit);
  const me = useMe();
  return (
    <SettingsPage keep="settings-agent-defaults" title="Agent defaults">
      <ThisWeek />
      {GROUPS.map((g) => {
        const rows = list.filter((s) => s.group === g && isAgentDefault(s));
        if (!rows.length) return null;
        return (
          <section key={g} className="flex flex-col">
            <h2 className="pb-1 text-xs font-medium text-muted">{g}</h2>
            {rows.map((s) => (
              <RegistryRow key={s.key} s={s} choices={s.key === 'model' ? models : undefined} lit={shown === s.key} after={AFTER[s.key]} />
            ))}
            {g === 'Screen capture' && <Captures show={showCaptures} />}
          </section>
        );
      })}
      <CompactionSettings />
      <QuietSettings />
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

const money = (usd: number) => `$${Math.round(usd).toLocaleString(APP_LOCALE)}`;
const day = (s: number) => new Date(s * 1000).toLocaleDateString(APP_LOCALE, { weekday: 'short', day: 'numeric', month: 'short' });

function ThisWeek() {
  const w = useRead('spend.week', {}).data;
  if (!w) return null;
  return (
    <section className="flex flex-col">
      <h2 className="pb-1 text-xs font-medium text-muted">This week</h2>
      <Row
        label={
          <span className="flex items-center gap-2">
            <CircleDollarSign size={14} className="text-muted" />
            Spend
          </span>
        }
        end={<span className="text-muted">{day(w.since)} – today</span>}
      >
        <span className="font-semibold tabular-nums text-fg">{money(w.usd)}</span>
        <span className="text-muted">at API prices</span>
      </Row>
      {w.by_model.length > 0 && (
        <Row label="By model">
          <div className="flex h-2 w-48 shrink-0 overflow-hidden rounded-full bg-border">
            {w.by_model.map((m, i) => (
              <span key={m.model} className={SERIES[i % SERIES.length]} style={{ width: `${m.share * 100}%` }} />
            ))}
          </div>
          {w.by_model.map((m, i) => (
            <span key={m.model} className="flex items-center gap-1 tabular-nums">
              <span className={`size-2 rounded-sm ${SERIES[i % SERIES.length]}`} />
              {m.model} {Math.round(m.share * 100)}%
            </span>
          ))}
        </Row>
      )}
    </section>
  );
}

/** How many captures agents took since Monday, and Show for the list. */
function Captures({ show }: { show: () => void }) {
  const caps = useRead('screen.history', {}).data?.captures;
  const since = useRead('spend.week', {}).data?.since;
  if (!caps) return null;
  const n = since ? caps.filter((c) => Date.parse(c.at) / 1000 >= since).length : caps.length;
  return (
    <Row
      label="Captures"
      end={
        <button type="button" onClick={show} className="text-accent hover:text-fg">
          Show
        </button>
      }
    >
      <span className="tabular-nums text-fg">{n} this week</span>
    </Row>
  );
}

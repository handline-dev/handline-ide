import { ago, until, listedModel, modelWord, summarizingLine } from '@handline/app-core/shared';
import { useAgentDetail, useAgentOptions, useAgentStrip, useAgents, usePending, useServes } from '@handline/app-data';
import { FoldVertical } from 'lucide-react';
import { useState, type KeyboardEvent } from 'react';
import { CardAction, MenuFact } from '#src/chat/agent/menuParts.tsx';
import { HoverCard } from '#src/ui/HoverCard.tsx';
import { Ring } from '#src/ui/Ring.tsx';
import { useNow } from '@handline/app-react';
import { COMPACTING_WORDS, useCompactNow, useCompacting } from '#src/chat/agent/compaction.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { useSettingItem } from '#src/settings/data/settingItem.ts';

/** The usual points, in thousands of tokens; only those within the setting's bounds are offered. */
const COMPACT_K = [100, 150, 200, 300];
const tokens = (n: number) => (n >= 1_000_000 ? `${n / 1_000_000}M` : n >= 1000 ? `${Math.round(n / 1000)}k` : String(n));

/** The agent's context in the message box: a ring of how full it is toward the point where it compacts, the daemon's own (ctx_limit: the
 * chosen context_k, or less where the model's window is too small for it). The ring turns colour from that point on, when this turn's end
 * compacts it. Resting on it shows the tokens against that point and the prompt cache's time left, with Compact now and the point to choose; a click keeps the card open. */
export function ContextRing({ agent }: { agent: string }) {
  const detail = useAgentDetail(agent).data;
  const read = useAgentStrip(agent);
  const strip = read.data;
  const compactNow = useCompactNow(agent);
  const now = useNow(30_000);
  const compacting = useCompacting(agent);
  const view = useAgents().data?.agents.find((a) => a.key === agent);
  // The chat's line without its `Context full · `: the ring already shows it.
  const said = summarizingLine(view?.handoff)?.replace(/^Context full · ./, (m) => m.slice(-1).toUpperCase());
  const waiting = view?.compact_waiting_since ?? null;
  const chosen = (Number(detail?.settings?.context_k) || 0) * 1000 || null;
  const current = useReadWith({ agent, chosen, at: read.dataUpdatedAt, stale: read.isStale });
  if (!detail) return null;
  const used = strip?.ctx_used ?? null;
  const limit = strip?.ctx_limit ?? chosen;
  const held = current && limit != null && chosen != null && limit < chosen ? limit : null;
  // Full toward the compaction point when both are known; else the share the daemon reports.
  const pct = used != null && limit ? (used / limit) * 100 : (detail.ctx_pct ?? strip?.ctx_pct ?? null);
  if (pct == null) return null;
  const over = limit != null && used != null && used >= limit;
  const cache = detail.cache_until ? Math.round((Date.parse(detail.cache_until) - now) / 60_000) : null;
  return (
    <HoverCard
      pin
      align="end"
      trigger={
        <button
          type="button"
          className="flex h-7 items-center gap-1 rounded-md px-1.5 text-xs text-muted outline-none hover:bg-hover/30 hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
        >
          <Ring value={Math.min(100, pct) / 100} tone={over ? 'warning' : 'muted'} />
          <span className={`tabular-nums ${over ? 'text-warning-text' : ''}`}>{`${Math.round(pct)}%`}</span>
        </button>
      }
    >
      <div className="flex min-w-64 flex-col gap-2 px-2 pt-1 pb-2">
        {!compacting && (over || waiting) && (
          <p className="text-xs text-warning-text">{`Compacts when this turn ends${waiting ? ` · waited ${ago(waiting, now)}` : ''}`}</p>
        )}
        {used != null && <ContextLine used={used} limit={limit} over={over} />}
      </div>
      {cache != null && cache > 0 && <MenuFact name="Prompt cache">{`${until(detail.cache_until, now)} left`}</MenuFact>}
      <div className="my-1 h-px bg-border" />
      <CompactAt agent={agent} point={chosen} held={held} model={strip?.model ?? null} />
      {compacting ? (
        <p className="flex h-7 items-center gap-2 px-2 text-sm text-muted">
          <FoldVertical size={14} className="animate-pulse" />
          {said ?? COMPACTING_WORDS[compacting]}
        </p>
      ) : (
        compactNow && (
          <CardAction icon={<FoldVertical size={14} />} onClick={compactNow}>
            Compact now
          </CardAction>
        )
      )}
    </HoverCard>
  );
}

/** Whether the strip was read with the limit chosen now: a new choice shows at once, its strip only once read again after the save. */
function useReadWith({ agent, chosen, at, stale }: { agent: string; chosen: number | null; at: number; stale: boolean }) {
  const saving = usePending('setting.set').some((p) => p.key === 'context_k' && p.agent === agent);
  const [seen, setSeen] = useState<{ agent: string; chosen: number | null; at: number } | null>(null);
  const same = seen?.agent === agent && seen.at === at;
  if (!saving && !stale && chosen !== null && !same) setSeen({ agent, chosen, at });
  return same && !saving && seen.chosen === chosen;
}

/** Tokens used of the compaction point as a bar that is full at that point, and the words: used of the point, and as a share of it. */
function ContextLine({ used, limit, over }: { used: number; limit: number | null; over: boolean }) {
  const scale = limit ?? used;
  return (
    <div className="flex flex-col gap-1">
      <div className="flex justify-between gap-6 text-xs">
        <span className="text-muted">Context</span>
        <span className="text-fg tabular-nums">
          {limit ? `${tokens(used)} / ${tokens(limit)}` : tokens(used)}
          {limit && <span className="text-muted">{` · ${Math.round((used / limit) * 100)}%`}</span>}
        </span>
      </div>
      <div className="h-1.5 rounded-full bg-border">
        <div
          className={`h-full rounded-full ${over ? 'bg-warning' : 'bg-accent'}`}
          style={{ width: `${scale ? Math.min(100, (used / scale) * 100) : 0}%` }}
        />
      </div>
    </div>
  );
}

/** Where it compacts, as a setting: the usual points within its bounds side by side, the one in force selected (another point in force
 * gets its own segment); a click sets it. Other… is always last: a click turns it into a field, set on Enter or on leaving it, Esc
 * leaves. Its name and bounds come from settings.list's context_k row. */
function CompactAt({
  agent,
  point,
  held,
  model,
}: {
  agent: string;
  point: number | null;
  /** The lower limit the running `model` holds the choice to, said beside the name; null when it does not. */
  held: number | null;
  model: string | null;
}) {
  const models = useAgentOptions(agent).data?.tool_models ?? [];
  const one = useSetOne(agent);
  const served = useServes('setting.set').served;
  const { item } = useSettingItem('context_k', { agent });
  const min = item?.min ?? -Infinity;
  const max = item?.max ?? Infinity;
  const usual = COMPACT_K.filter((k) => k >= min && k <= max);
  const chosen = point ? point / 1000 : null;
  const custom = chosen != null && !usual.includes(chosen);
  const [typed, setTyped] = useState<string | null>(null);
  if (!served || !item) return null;
  const apply = (k: number) => k !== chosen && one.set('context_k', k, { agent });
  const take = () => {
    const k = Math.round(Number(typed));
    if (typed && k >= min && k <= max) apply(k);
    setTyped(null);
  };
  const seg =
    'h-6 rounded-sm px-2 text-xs text-muted tabular-nums outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-accent aria-checked:bg-bg aria-checked:text-fg';
  const takeOnKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') take();
    if (e.key === 'Escape') {
      e.stopPropagation();
      setTyped(null);
    }
  };
  return (
    // The name above its choices: side by side the last one (another point) was cut off at the card's edge.
    <div className="flex flex-col gap-1.5 px-2 py-1">
      <div className="flex justify-between gap-6 text-xs">
        <span className="text-muted">{item.label}</span>
        {held != null && model && (
          <span className="text-fg tabular-nums">{`At most ${tokens(held)} on ${modelWord(model, listedModel(models, model))}`}</span>
        )}
      </div>
      <div role="radiogroup" aria-label={item.label} className="flex gap-1 rounded-lg bg-surface p-1">
        {usual.map((k) => (
          <button key={k} type="button" role="radio" aria-checked={k === chosen} onClick={() => apply(k)} className={seg}>
            {tokens(k * 1000)}
          </button>
        ))}
        {/* A point in force that is not one of the usual: its own segment, selected. */}
        {custom && (
          <button type="button" role="radio" aria-checked onClick={() => undefined} className={seg}>
            {tokens(chosen * 1000)}
          </button>
        )}
        {/* Any other point, always there: a click turns it into a field. */}
        {typed == null ? (
          <button type="button" aria-label="Other point" onClick={() => setTyped(custom ? String(chosen) : '')} className={seg}>
            Other…
          </button>
        ) : (
          <label className={`flex items-center bg-bg text-fg shadow-popover ${seg}`}>
            <input
              autoFocus
              inputMode="numeric"
              aria-label={`${item.label}, in thousands of tokens`}
              // eslint-disable-next-line kept/use-kept -- saved or dropped on blur, so leaving the tab leaves nothing unsaved
              value={typed}
              onFocus={(e) => e.target.select()}
              onChange={(e) => setTyped(e.target.value.replace(/\D/g, ''))}
              onKeyDown={takeOnKey}
              onBlur={take}
              className="w-8 bg-transparent text-right outline-none"
            />
            k
          </label>
        )}
      </div>
    </div>
  );
}

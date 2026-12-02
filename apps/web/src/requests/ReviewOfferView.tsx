// A step-down offer read whole: the question, the levels with Yes's step on them, the ten looks it rests on, what Yes changes.
import { useAgentReview, useNameOf } from '@handline/app-data';
import { ArrowRight, Eye, ShieldCheck } from 'lucide-react';
import type { ReactNode } from 'react';
import { useRequests } from '#src/requests/data.ts';
import { TurnQuick } from '#src/requests/TurnQuick.tsx';
import { ago } from '#src/format/time.ts';
import { useRefs } from '#src/ui/refs.tsx';
import { LEVEL_WORD, Ladder, Looks, RUN, WORK_WORD, type Work } from '#src/settings/reviewRecord.tsx';

/** "1 in 2" as "1 of 2"; Every and None as they are. */
const share = (word: string) => word.replace(' in ', ' of ');
/** The looks Yes skips: "1 in 2" as "Other 1 of 2". */
const others = (word: string) => {
  const n = Number(word.split(' in ')[1]);
  return n ? `Other ${n - 1} of ${n}` : 'Others';
};

export function ReviewOfferView({ agent, work }: { agent: string; work: string }) {
  const nameOf = useNameOf();
  const refs = useRefs();
  const turn = useRequests().turn.find((x) => x.warning?.kind === 'review' && x.warning.agent === agent && x.warning.work === work);
  const ladder = useAgentReview(agent).data?.ladder;
  const rung = ladder?.find((r) => r.work === work);
  if (!ladder) return null;
  const to = turn?.warning?.level;
  const last = rung?.record.slice(-RUN) ?? [];
  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto flex max-w-3xl flex-col gap-6 px-6 py-5 text-sm">
        <div className="flex items-start gap-3">
          <div className="min-w-0 flex-1">
            <h1 className="text-lg font-semibold text-fg">
              {turn ? refs(turn.title) : `${nameOf(agent)}'s ${WORK_WORD[work as Work] ?? work} changes`}
            </h1>
            <p className="text-xs text-muted">{['daemon', turn ? ago(turn.last_at) : 'Answered'].join(' · ')}</p>
          </div>
          {turn && (
            <div className="flex shrink-0 gap-2">
              <TurnQuick p={turn} />
            </div>
          )}
        </div>
        {rung && to && (
          <section className="flex flex-col gap-2">
            <Ladder now={rung.level} to={to} />
            <p className="flex gap-5 text-xs text-muted">
              <Rule from={`${RUN} OK in a row`} to="One step" />
              <Rule from="Send back" to="Every" />
            </p>
          </section>
        )}
        {rung && (
          <section className="flex flex-col gap-1">
            <h2 className="text-xs font-medium text-muted">
              OK at first look {last.filter((x) => x.ok_first).length} / {last.length}
            </h2>
            <Looks record={rung.record} />
          </section>
        )}
        {to && (
          <section className="flex flex-col gap-1.5">
            <h2 className="text-xs font-medium text-muted">After Yes</h2>
            <After icon={<Eye size={14} />}>You look: {share(LEVEL_WORD[to])}</After>
            <After icon={<ShieldCheck size={14} />}>{others(LEVEL_WORD[to])}: land after checks</After>
          </section>
        )}
      </div>
    </div>
  );
}

function After({ icon, children }: { icon: ReactNode; children: ReactNode }) {
  return (
    <p className="flex items-center gap-2 text-fg">
      <span className="text-muted">{icon}</span>
      {children}
    </p>
  );
}

function Rule({ from, to }: { from: string; to: string }) {
  return (
    <span className="flex items-center gap-1">
      {from}
      <ArrowRight size={12} />
      {to}
    </span>
  );
}

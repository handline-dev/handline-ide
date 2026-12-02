// A step-down offer read whole: the question, the level Yes moves from and to, the last ten first looks it rests on, and its answers.
import { useAgentReview, useNameOf } from '@handline/app-data';
import { ArrowRight } from 'lucide-react';
import { useRequests } from '#src/requests/data.ts';
import { TurnQuick } from '#src/requests/TurnQuick.tsx';
import { ago } from '#src/format/time.ts';
import { useRefs } from '#src/ui/refs.tsx';
import { Dots, LEVEL_WORD, WORK_WORD, type Work } from '#src/settings/reviewRecord.tsx';

export function ReviewOfferView({ agent, work }: { agent: string; work: string }) {
  const nameOf = useNameOf();
  const refs = useRefs();
  const turn = useRequests().turn.find((x) => x.warning?.kind === 'review' && x.warning.agent === agent && x.warning.work === work);
  const ladder = useAgentReview(agent).data?.ladder;
  const rung = ladder?.find((r) => r.work === work);
  if (!ladder) return null;
  const to = turn?.warning?.level;
  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto flex max-w-3xl flex-col gap-5 px-6 py-5 text-sm">
        <div className="flex items-start gap-3">
          <div className="min-w-0 flex-1">
            <h1 className="text-lg font-semibold text-fg">
              {turn ? refs(turn.title) : `${nameOf(agent)}'s ${WORK_WORD[work as Work] ?? work} results`}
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
          <section className="flex flex-col gap-1">
            <h2 className="text-xs font-medium text-muted">{WORK_WORD[rung.work]} results you look at</h2>
            <p className="flex items-center gap-2 text-fg">
              {LEVEL_WORD[rung.level]}
              <ArrowRight size={14} className="text-muted" />
              <span className="font-medium">{LEVEL_WORD[to]}</span>
            </p>
          </section>
        )}
        {rung && (
          <section className="flex flex-col gap-1.5">
            <h2 className="text-xs font-medium text-muted">{turn?.warning?.line ?? 'First looks'}</h2>
            <Dots record={rung.record} linked />
          </section>
        )}
      </div>
    </div>
  );
}

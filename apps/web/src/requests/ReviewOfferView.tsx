// A step-down offer read whole: the question in plain words, and the looks it rests on.
import { useAgentReview, useNameOf } from '@handline/app-data';
import { Check, X } from 'lucide-react';
import { OfferPicture } from '#src/requests/OfferPicture.tsx';
import { agentSettingsOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { useRequests } from '#src/requests/data.ts';
import { TurnQuick } from '#src/requests/TurnQuick.tsx';
import { ago } from '#src/format/time.ts';
import { LEVEL_WORD, Looks, RUN, WORK_WORD, type Work } from '#src/settings/reviewRecord.tsx';

/** The offer as a plain question: "1 in 2" as "every 2nd", the rest landing once checks pass. */
const question = (level: string, name: string, work: string) => {
  const n = Number(level.split(' in ')[1]);
  const which = n === 2 ? 'every 2nd' : n === 3 ? 'every 3rd' : `every ${n}th`;
  return n
    ? `Look at only ${which} ${work} change from ${name}? The rest land once checks pass.`
    : `Stop looking at ${name}'s ${work} changes?`;
};

export function ReviewOfferView({ agent, work }: { agent: string; work: string }) {
  const nameOf = useNameOf();
  const turn = useRequests().turn.find((x) => x.warning?.kind === 'review' && x.warning.agent === agent && x.warning.work === work);
  const ladder = useAgentReview(agent).data?.ladder;
  const rung = ladder?.find((r) => r.work === work);
  const settings = useOpenable(agentSettingsOf(agent));
  if (!ladder) return null;
  const to = turn?.warning?.level;
  const last = rung?.record.slice(-RUN) ?? [];
  const oks = last.filter((x) => x.ok_first).length;
  const workWord = WORK_WORD[work as Work] ?? work;
  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto flex max-w-3xl flex-col gap-6 px-6 py-5 text-sm">
        <section className="flex flex-col gap-1">
          <p className="text-xs text-muted">{['daemon', turn ? ago(turn.last_at) : 'Answered'].join(' · ')}</p>
          <h1 className="text-lg font-semibold text-fg">
            {nameOf(agent)} · {workWord}: OK at first look {oks} / {last.length}
          </h1>
        </section>
        {to && rung && (
          <section className="flex items-center gap-3 border-y border-border py-3">
            <span className="min-w-0 flex-1 font-medium text-fg">{question(LEVEL_WORD[to], nameOf(agent), workWord.toLowerCase())}</span>
            {turn && <TurnQuick p={turn} />}
          </section>
        )}
        {rung && (
          <section className="flex flex-col gap-1">
            <h2 className="flex items-center gap-1.5 text-xs font-medium text-muted">
              <Check size={12} className="text-success" />
              Passed · {oks === RUN ? `${RUN} in a row` : oks}
            </h2>
            <Looks record={rung.record} ok />
          </section>
        )}
        {rung && (
          <section className="flex flex-col gap-1">
            <h2 className="flex items-center gap-1.5 text-xs font-medium text-muted">
              <X size={12} className="text-warning" />
              Missed · {last.length - oks}
            </h2>
            {last.length - oks > 0 && <Looks record={rung.record} ok={false} />}
          </section>
        )}
        {to && rung && (
          <OfferPicture every={Number(LEVEL_WORD[to].split(' in ')[1] ?? 0)} work={workWord.toLowerCase()} settings={settings} />
        )}
      </div>
    </div>
  );
}

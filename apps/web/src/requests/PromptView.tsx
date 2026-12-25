// An agent's permission ask or question, read beside the Requests list: who asks, and the chat's own card to answer it. Answered, it stays
// with how it ended.
import {
  answerSaid,
  NO_LONGER_WAITING,
  promptSettledKey,
  useAgentDetail,
  useData,
  useNameOf,
  usePromptAnswered,
  useSettled,
} from '@handline/app-data';
import { promptHead } from '@handline/app-core/shared';
import type { Prompt } from '@handline/client';
import { Check, ChevronRight, Hand, MessageSquare, Minus, X } from 'lucide-react';
import { PromptBox } from '#src/chat/PromptCard.tsx';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { useKept } from '@handline/app-react';
import { Ended } from '#src/ui/Ended.tsx';
import { DetailHeader } from '#src/requests/DetailHeader.tsx';
import type { AskedPrompt } from '#src/requests/chosen.ts';

/** `id`: the prompt the row is about; another one its agent stands on since is a row of its own. */
export function PromptView({ agent, id, at, title, ask, gone }: AskedPrompt) {
  const nameOf = useNameOf();
  const open = useOpenable(chatOf(agent));
  const detail = useAgentDetail(agent).data;
  const now = detail?.prompt?.id === id ? detail.prompt : null;
  // The daemon gives only the open prompt, so the one shown is kept with the tab for when it ends.
  const [kept, keep] = useKept<Prompt | null>(`prompt:${id}`, null);
  if (now && now !== kept) keep(now);
  const p = now ?? kept;
  const { daemon } = useData();
  const settled = useSettled(promptSettledKey(daemon, agent, id));
  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto flex max-w-3xl flex-col gap-3 px-6 py-5 text-sm">
        <DetailHeader
          icon={<Hand size={16} className="text-warning-text" />}
          title={p ? promptHead(p).title : (title ?? 'A request')}
          asker={agent}
          at={at}
          end={p && !now && gone ? <HowEnded agent={agent} p={p} /> : undefined}
        />
        {!p && ask && (
          <section className="flex flex-col gap-1">
            <h2 className="text-xs font-medium text-muted">Command</h2>
            <pre className="font-mono text-xs [overflow-wrap:anywhere] whitespace-pre-wrap text-fg">{ask}</pre>
          </section>
        )}
        {p && (
          <PromptBox
            agent={agent}
            p={p}
            commandWhole
            titled={false}
            ended={settled ? <GoneLine agent={agent} id={id} /> : undefined}
            footer={
              <button
                type="button"
                {...open}
                className="flex min-h-9 w-full items-center gap-3 rounded-md px-2 text-left hover:bg-hover focus-visible:bg-hover"
              >
                <span className="grid w-3 shrink-0 place-items-center">
                  <MessageSquare size={14} className="text-muted" />
                </span>
                <span className="min-w-0 flex-1 truncate text-fg">Open {nameOf(agent)}&apos;s chat</span>
                <ChevronRight size={14} className="shrink-0 text-muted" />
              </button>
            }
          />
        )}
        {!p && detail && gone && <GoneLine agent={agent} id={id} />}
        {!p && detail && (
          <button
            type="button"
            {...open}
            className="flex min-h-9 w-full items-center gap-3 rounded-md px-2 text-left hover:bg-hover focus-visible:bg-hover"
          >
            <MessageSquare size={14} className="text-muted" />
            <span className="min-w-0 flex-1 truncate text-fg">Open {nameOf(agent)}&apos;s chat</span>
            <ChevronRight size={14} className="shrink-0 text-muted" />
          </button>
        )}
      </div>
    </div>
  );
}

function HowEnded({ agent, p }: { agent: string; p: Prompt }) {
  const choice = usePromptAnswered(agent, p.id);
  if (choice === undefined) return <GoneLine agent={agent} id={p.id} />;
  const { yes, text } = answerSaid(p, choice);
  return <Ended icon={yes === false ? X : Check} said={text} />;
}

/** Ended without an answer from this app: the daemon's own sentence when it refused ours as settled, else the plain words. */
function GoneLine({ agent, id }: { agent: string; id: string }) {
  const { daemon } = useData();
  const settled = useSettled(promptSettledKey(daemon, agent, id));
  if (!settled) return <Ended icon={Minus} said={NO_LONGER_WAITING} />;
  const icon = settled.same ? Check : /den|reject|cancel/i.test(settled.outcome) ? X : settled.outcome ? Check : Minus;
  return <Ended icon={icon} said={settled.reason} ok={settled.same} at={settled.at} />;
}

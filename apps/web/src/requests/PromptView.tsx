// An agent's permission ask or question, read beside the Requests list: who asks, and the chat's own card to answer it. Answered, it stays
// with how it ended.
import { answerSaid, NO_LONGER_WAITING, useAgentDetail, useNameOf, usePromptAnswered } from '@handline/app-data';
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
        {!p && detail && gone && <Ended icon={Minus} said={NO_LONGER_WAITING} />}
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
  if (choice === undefined) return <Ended icon={Minus} said={NO_LONGER_WAITING} />;
  const { yes, text } = answerSaid(p, choice);
  return <Ended icon={yes === false ? X : Check} said={text} />;
}

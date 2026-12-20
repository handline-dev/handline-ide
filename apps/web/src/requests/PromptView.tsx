// An agent's permission ask or question, read beside the Requests list: who asks, and the chat's own card to answer it. Answered, it stays
// with how it ended.
import { answerSaid, NO_LONGER_WAITING, useAgentDetail, useNameOf, usePromptAnswered } from '@handline/app-data';
import type { Prompt } from '@handline/client';
import { Check, ChevronRight, MessageSquare, Minus, X } from 'lucide-react';
import { PromptBox } from '#src/chat/PromptCard.tsx';
import { agoOrDate } from '@handline/app-core/shared';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { useTabState } from '#src/persist/tabState.ts';
import { Ended } from '#src/ui/Ended.tsx';
import { Name } from '#src/ui/Face.tsx';

/** `id`: the prompt the row is about; another one its agent stands on since is a row of its own. */
export function PromptView({ agent, id, at }: { agent: string; id: string; at: string }) {
  const nameOf = useNameOf();
  const open = useOpenable(chatOf(agent));
  const detail = useAgentDetail(agent).data;
  const now = detail?.prompt?.id === id ? detail.prompt : null;
  // The daemon gives only the open prompt, so the one shown is kept with the tab for when it ends.
  const [kept, keep] = useTabState<Prompt | null>(`prompt:${id}`, null);
  if (now && now !== kept) keep(now);
  const p = now ?? kept;
  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto flex max-w-3xl flex-col gap-3 px-6 py-5 text-sm">
        <p className="truncate text-xs text-muted">
          Asked by <Name who={agent} /> · {agoOrDate(at)}
        </p>
        {p && (
          <PromptBox
            agent={agent}
            p={p}
            commandWhole
            ended={now ? undefined : <HowEnded agent={agent} p={p} />}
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
        {!p && detail && <Ended icon={Minus} said={NO_LONGER_WAITING} />}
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

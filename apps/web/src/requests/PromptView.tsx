// An agent's permission ask or question, read beside the Requests list: who asks, and the chat's own card to answer it.
import { useNameOf } from '@handline/app-data';
import { MessageSquare } from 'lucide-react';
import { PromptCard } from '#src/chat/PromptCard.tsx';
import { agoOrDate } from '@handline/app-core/shared';
import { chatOf } from '#src/layout/kinds.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { Button } from '#src/ui/Button.tsx';

export function PromptView({ agent, at }: { agent: string; at: string }) {
  const nameOf = useNameOf();
  const open = useOpenable(chatOf(agent));
  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto flex max-w-3xl flex-col gap-3 px-6 py-5 text-sm">
        <div className="flex items-center gap-3">
          <p className="min-w-0 flex-1 truncate text-xs text-muted">
            Asked by {nameOf(agent)} · {agoOrDate(at)}
          </p>
          <Button icon={<MessageSquare />} {...open}>
            Open chat
          </Button>
        </div>
        <PromptCard agent={agent} commandWhole />
      </div>
    </div>
  );
}

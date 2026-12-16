import { useChatActions } from '@handline/app-data';
import { RefreshCw, Trash2, type LucideIcon } from 'lucide-react';

function Act({ icon: Icon, word, color, onClick }: { icon: LucideIcon; word: string; color: string; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`flex h-6 shrink-0 items-center gap-1 rounded-md px-1.5 font-medium outline-none hover:bg-hover focus-visible:ring-2 focus-visible:ring-accent ${color}`}
    >
      <Icon size={14} />
      {word}
    </button>
  );
}

/** Under a message of mine that did not go: why, and what to do with it. Retry puts it back as a message being sent. */
export function NotSent({ agent, id, reason }: { agent: string; id: number; reason: string | null }) {
  const { retry, discard } = useChatActions(agent);
  return (
    <div className="mt-1 flex min-h-6 max-w-150 items-center gap-1 text-xs">
      <span role="note" className="mr-0.5 min-w-0 break-words text-danger">
        {reason ? `Not sent: ${reason}` : 'Not sent'}
      </span>
      <Act icon={RefreshCw} word="Retry" color="text-accent" onClick={() => retry(id)} />
      <Act icon={Trash2} word="Discard" color="text-muted" onClick={() => discard(id)} />
    </div>
  );
}

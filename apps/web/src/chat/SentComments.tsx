// A message of line comments sent from a diff, as the chat shows it: each comment's file and line over its words, the quoted code left
// out (the agent got it whole). A press opens the diff at that line.
import type { SentItem } from '#src/changes/sentComments.ts';
import { focusIn } from '#src/layout/focus.ts';
import { useOpenable } from '#src/layout/openable.tsx';

function Item({ agent, item }: { agent: string; item: SentItem }) {
  const open = useOpenable('diff', { focus: () => focusIn('diff', agent, item.line ? `${item.path}\n${item.line}` : item.path) });
  return (
    <button type="button" {...open} className="flex flex-col items-start text-left">
      <span className="font-mono text-xs text-accent">{item.label}</span>
      <span className="break-words whitespace-pre-wrap">{item.words}</span>
    </button>
  );
}

export function SentComments({ agent, lead, items }: { agent: string; lead: string; items: SentItem[] }) {
  return (
    <div className="flex flex-col gap-2">
      {lead && <p className="whitespace-pre-wrap">{lead}</p>}
      {items.map((item, i) => (
        <Item key={i} agent={agent} item={item} />
      ))}
    </div>
  );
}

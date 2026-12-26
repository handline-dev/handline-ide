// The viewer's send button as a split: "Send to <name> chat", and a chevron that picks another agent to send to.
import { useAgents, useNameOf } from '@handline/app-data';
import { ChevronDown, SendHorizontal } from 'lucide-react';
import { Button } from '#src/ui/Button.tsx';
import { NamePicker } from '#src/ui/NamePicker.tsx';

const LIKELY = 5;

export function SendTarget({
  agent,
  target,
  onTarget,
  disabled,
  onSend,
}: {
  /** The agent the picture goes to unless another is picked. */
  agent: string;
  target: string;
  onTarget: (agent: string) => void;
  disabled: boolean;
  onSend: () => void;
}) {
  const agents = useAgents().data?.agents ?? [];
  const here = agents.find((a) => a.key === agent)?.workspace;
  const nameOf = useNameOf(here);
  const everyone = [...new Set([agent, ...agents.map((a) => a.key)])];
  const mine = agents.filter((a) => a.workspace === here).map((a) => a.key);
  const likely = [...new Set([agent, ...mine])].slice(0, LIKELY);
  return (
    <span className="inline-flex">
      <Button
        variant="primary"
        icon={<SendHorizontal />}
        title="Send to chat (⌘Enter)"
        disabled={disabled}
        onClick={onSend}
        className="h-8 rounded-r-none"
      >
        Send to {nameOf(target)} chat
      </Button>
      <NamePicker
        side="top"
        over
        trigger={
          <Button
            variant="primary"
            icon={<ChevronDown />}
            aria-label="Send to another agent"
            className="h-8 rounded-l-none border-l border-accent-fg/30 px-1.5"
          />
        }
        everyone={everyone}
        likely={likely}
        label={nameOf}
        note={(n) => (n === agent ? 'Now' : undefined)}
        own={(n) => !!here && agents.find((a) => a.key === n)?.workspace === here}
        placeholder="Find an agent"
        onPick={onTarget}
      />
    </span>
  );
}

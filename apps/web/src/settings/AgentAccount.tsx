// The agent page's Account row: the account it runs on as a menu (the same list as the chat's "Move to another account"), and its room left.
import { useAccounts, useAgentDetail } from '@handline/app-data';
import { ChevronDown, KeyRound } from 'lucide-react';
import { useRef, useState } from 'react';
import { fiveHourLeft, MoveSections, useMoveChoices } from '#src/chat/agent/AccountItem.tsx';
import { Row } from '#src/settings/RegistryRow.tsx';
import { control } from '#src/ui/Field.tsx';
import { CloseCard } from '#src/ui/HoverCard.tsx';
import { MenuAt } from '#src/ui/Menu.tsx';

export function AgentAccount({ agent }: { agent: string }) {
  const account = useAgentDetail(agent).data?.account;
  if (!account) return null;
  return <AccountRow agent={agent} account={account} />;
}

function AccountRow({ agent, account }: { agent: string; account: string }) {
  const anchor = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const mine = useAccounts().data?.accounts.find((a) => a.name === account);
  const choices = useMoveChoices(agent, account, { withCurrent: true });
  return (
    <Row label="Account">
      <div className="w-40">
        <button
          ref={anchor}
          type="button"
          aria-label="Account"
          disabled={!choices}
          onClick={() => setOpen(true)}
          className={`${control} flex items-center gap-1.5 text-left`}
        >
          <KeyRound size={14} className="shrink-0 text-muted" />
          <span className="min-w-0 flex-1 truncate">{mine?.label ?? account}</span>
          <ChevronDown size={14} className="shrink-0 text-muted" />
        </button>
      </div>
      {mine?.five_hour && <span className="text-xs text-muted tabular-nums">{fiveHourLeft(mine)}</span>}
      {choices && (
        <MenuAt anchor={anchor} open={open} onOpenChange={setOpen} align="start">
          <CloseCard.Provider value={() => setOpen(false)}>
            <div className="w-64">
              <MoveSections agent={agent} choices={choices} indent={false} />
            </div>
          </CloseCard.Provider>
        </MenuAt>
      )}
    </Row>
  );
}

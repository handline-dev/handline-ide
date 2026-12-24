import { useNow } from '@handline/app-react';
import { useAgents, useWrite } from '@handline/app-data';
import { agoOrDate } from '@handline/app-core/shared';
import { CircleStop, ExternalLink, Server } from 'lucide-react';
import { useState } from 'react';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { chip } from '#src/chat/agent/menuParts.tsx';
import { CommandBox } from '#src/chat/agent/CommandBox.tsx';
import { webOf } from '#src/layout/kinds.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { pageServersOf } from '#src/tools/pageServers.ts';
import { serverUrl } from '#src/tools/ServerPicker.tsx';
import { PopRow } from '#src/chat/agent/PopRow.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { uuid } from '#src/ui/uuid.ts';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Popover } from '#src/ui/Popover.tsx';

const page = (s: Parameters<typeof serverUrl>[0]) => webOf(serverUrl(s));

/** On the line under the message box: how many servers the agent runs, the same mark the sidebar row carries; a click lists each with
 *  its address, how long it has run and Open (its page, in the agent's web tab), a click on a row unfolding its command. Nothing while none run. */
export function ServersItem({ agent }: { agent: string }) {
  const listed = useAgents().data?.agents.find((a) => a.key === agent);
  const servers = listed ? pageServersOf(listed) : [];
  const now = useNow();
  const stop = useWrite('agent.server.stop', agent);
  const [open, setOpen] = useState<string | null>(null);
  const keep = useKeepPlace(open);
  // eslint-disable-next-line no-restricted-syntax -- a server's page opens as a Web tab of the agent, which useOpenable cannot pass
  const openTab = useOpenTab();
  if (servers.length === 0) return null;
  return (
    <Popover
      side="top"
      align="start"
      trigger={
        <button type="button" className={`${chip} shrink-0`}>
          <Server size={13} className="shrink-0" />
          <span>
            {servers.length}
            <span className="sr-only @2xl:not-sr-only"> {servers.length === 1 ? 'server' : 'servers'}</span>
          </span>
        </button>
      }
    >
      <ul className="-m-3 w-md divide-y divide-border">
        {servers.map((s) => {
          const key = `${s.pid}:${s.port}`;
          const unfolded = open === key;
          return (
            <PopRow
              key={key}
              icon={<Server size={13} aria-hidden />}
              name={serverUrl(s).replace('http://', '')}
              since={agoOrDate(s.since, now)}
              open={unfolded}
              onToggle={() => setOpen(unfolded ? null : key)}
              keep={keep}
              actions={
                <>
                  <IconButton
                    label="Open"
                    className="relative"
                    // eslint-disable-next-line no-restricted-syntax -- opens as a Web tab of the agent, which useOpenable cannot pass
                    onClick={() => openTab(page(s), 'side', { from: agent })}
                  >
                    <ExternalLink size={14} />
                  </IconButton>
                  <IconButton
                    label="Stop"
                    busy={stop.isPending}
                    className="relative text-fg!"
                    onClick={() =>
                      stop.mutate({ agent, port: s.port, request_id: uuid() }, { onError: (e) => toastFailed('Not stopped', e) })
                    }
                  >
                    <CircleStop size={14} />
                  </IconButton>
                </>
              }
            >
              <CommandBox command={s.command} />
            </PopRow>
          );
        })}
      </ul>
    </Popover>
  );
}

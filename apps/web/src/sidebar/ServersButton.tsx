// The status bar's servers: how many web pages the agents' servers serve now, a list of them; a row opens its page as a Web tab of its agent.
import { useNow } from '@handline/app-react';
import { useAgents, useNameOf, useRead } from '@handline/app-data';
import { agoOrDate } from '@handline/app-core/shared';
import { ExternalLink, Server } from 'lucide-react';
import { useState, type RefObject } from 'react';
import { webOf } from '#src/layout/kinds.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { machineOf } from '#src/tools/webMachine.ts';
import { usePageServers, type PageServer } from '#src/tools/pageServers.ts';
import { serverUrl } from '#src/tools/ServerPicker.tsx';
import { Popover } from '#src/ui/Popover.tsx';

export function ServersButton({ bar }: { bar: RefObject<HTMLDivElement | null> }) {
  const [open, setOpen] = useState(false);
  const servers = usePageServers();
  const nameOf = useNameOf();
  const now = useNow();
  const agents = useAgents().data?.agents;
  const nodes = useRead('node.status', {}).data?.nodes ?? [];
  // eslint-disable-next-line no-restricted-syntax -- a server's page opens as a Web tab of the agent, which useOpenable cannot pass
  const openTab = useOpenTab();
  const show = (from: string, server: PageServer) => {
    const page = webOf(serverUrl(server));
    openTab(page, 'side', { from });
    setOpen(false);
  };
  if (!servers.length) return null;
  const word = servers.length === 1 ? '1 server' : `${servers.length} servers`;
  return (
    <Popover
      side="top"
      align="end"
      corner={bar}
      open={open}
      onOpenChange={setOpen}
      trigger={
        <button type="button" aria-label={word} title="Servers" className="flex h-5 items-center gap-1 tabular-nums">
          <Server size={14} />
          {word}
        </button>
      }
    >
      <div className="flex w-96 flex-col gap-1">
        <p className="px-2 pb-1 text-xs font-medium text-muted">Servers</p>
        {servers.map(({ agent, server }) => {
          const machine = machineOf(agent.key, agents, nodes)?.name;
          const [workspace] = agent.key.split('.');
          return (
            <button
              key={`${agent.key}:${server.pid}:${server.port}`}
              type="button"
              onClick={() => show(agent.key, server)}
              className="flex items-center gap-2 rounded-md px-2 py-1.5 text-left hover:bg-hover/30"
            >
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="truncate text-sm text-fg">
                  {serverUrl(server).replace('http://', '')} · {workspace} · {nameOf(agent.key)}
                </span>
                <span className="truncate text-xs text-muted" title={server.command}>
                  {[server.command, machine && `on ${machine}`, agoOrDate(server.since, now)].filter(Boolean).join(' · ')}
                </span>
              </span>
              <ExternalLink size={14} className="shrink-0 text-muted" aria-hidden />
            </button>
          );
        })}
      </div>
    </Popover>
  );
}

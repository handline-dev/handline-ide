// The status bar's servers: how many web pages the agents' servers serve now, a list of them; a row opens its page as a Web tab of its agent.
import { useNow } from '@handline/app-react';
import type { AgentView } from '@handline/client';
import { useAgents, useNameOf, useRead, useWrite } from '@handline/app-data';
import { agoOrDate } from '@handline/app-core/shared';
import { CircleStop, ExternalLink, Server } from 'lucide-react';
import { useState, type RefObject } from 'react';
import { webOf } from '#src/layout/kinds.tsx';
import { useOpenTab } from '#src/layout/openTab.tsx';
import { machineOf } from '#src/tools/webMachine.ts';
import { usePageServers, type PageServer } from '#src/tools/pageServers.ts';
import { serverUrl } from '#src/tools/ServerPicker.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Popover } from '#src/ui/Popover.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { uuid } from '#src/ui/uuid.ts';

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
  // The servers asked to stop, each busy until it leaves the list.
  const [stopping, setStopping] = useState<ReadonlySet<string>>(new Set());
  const stopServer = useWrite('agent.server.stop');
  const keyOf = ({ agent, server }: { agent: AgentView; server: PageServer }) => `${agent.key}:${server.pid}:${server.port}`;
  const stop = (rows: typeof servers) => {
    setStopping((s) => new Set([...s, ...rows.map(keyOf)]));
    for (const row of rows)
      stopServer.mutate(
        { agent: row.agent.key, port: row.server.port, request_id: uuid() },
        {
          onError: (e) => {
            setStopping((s) => new Set([...s].filter((k) => k !== keyOf(row))));
            toastFailed('Not stopped', e);
          },
        },
      );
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
        <button type="button" aria-label={word} title={word} className="flex h-5 shrink-0 items-center gap-1 tabular-nums">
          <Server size={14} />
          <span>
            {servers.length}
            <span className="hidden @[38.5rem]:inline">{servers.length === 1 ? ' server' : ' servers'}</span>
          </span>
        </button>
      }
    >
      <div className="flex w-96 flex-col gap-1">
        <div className="flex items-center justify-between px-2 pb-1">
          <p className="text-xs font-medium text-muted">Servers</p>
          {servers.length > 1 && (
            <button
              type="button"
              onClick={() => stop(servers.filter((r) => !stopping.has(keyOf(r))))}
              className="rounded-sm text-xs text-accent hover:underline"
            >
              Stop all
            </button>
          )}
        </div>
        {servers.map(({ agent, server }) => {
          const machine = machineOf(agent.key, agents, nodes)?.name;
          const [workspace] = agent.key.split('.');
          return (
            <div key={keyOf({ agent, server })} className="flex items-center gap-1 rounded-md hover:bg-hover/30">
              <button
                type="button"
                onClick={() => show(agent.key, server)}
                className="flex min-w-0 flex-1 items-center gap-2 px-2 py-1.5 text-left"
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
              <Button
                size="sm"
                icon={<CircleStop />}
                className="mr-1 shrink-0"
                busy={stopping.has(keyOf({ agent, server }))}
                onClick={() => stop([{ agent, server }])}
              >
                Stop
              </Button>
            </div>
          );
        })}
      </div>
    </Popover>
  );
}

// An agent page's read-only lists: its MCP servers, its project rules (each with Show, the text under its row) and its schedules.
import { Unfold } from '#src/ui/Grow.tsx';
import { useAgentContext, useRead } from '@handline/app-data';
import { Clock, FileText, Plug } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { count } from '#src/format/count.ts';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';

const named = (icon: ReactNode, name: ReactNode) => (
  <span className="flex min-w-0 items-center gap-2">
    <span className="shrink-0 text-muted">{icon}</span>
    <span className="truncate">{name}</span>
  </span>
);

export function McpServers({ agent }: { agent: string }) {
  const servers = useRead('agent.get', { agent }).data?.mcp_servers ?? [];
  if (!servers.length) return null;
  return (
    <Section title="MCP servers">
      {servers.map((s) => (
        <Row key={s.name} label={named(<Plug size={14} />, s.name)}>
          <span className="truncate font-mono text-muted">{s.transport === 'stdio' ? `stdio · ${s.target}` : s.target}</span>
        </Row>
      ))}
    </Section>
  );
}

const lines = (text: string) => text.split('\n').length;

export function ProjectRules({ agent }: { agent: string }) {
  const rules = useRead('agent.get', { agent }).data?.project_rules ?? [];
  const role = useAgentContext(agent).data?.role?.text ?? '';
  const [open, setOpen] = useState<string>();
  if (!rules.length && !role) return null;
  const toggle = (key: string) => setOpen(open === key ? undefined : key);
  return (
    <Section title="Project rules">
      {rules.map((r) => (
        <Shown key={r.path} name={r.name} what={count(r.lines, 'line')} open={open === r.path} toggle={() => toggle(r.path)}>
          <FileBody agent={agent} path={r.path} />
        </Shown>
      ))}
      {role && (
        <Shown name="Role" what={count(lines(role), 'line')} open={open === 'role'} toggle={() => toggle('role')}>
          {role}
        </Shown>
      )}
    </Section>
  );
}

function Shown({
  name,
  what,
  open,
  toggle,
  children,
}: {
  name: string;
  what: string;
  open: boolean;
  toggle: () => void;
  children: ReactNode;
}) {
  const keep = useKeepPlace(open);
  return (
    <>
      <Row
        label={named(<FileText size={14} />, name)}
        end={
          <button type="button" {...keep} aria-expanded={open} onClick={toggle} className="text-accent hover:text-fg">
            {open ? 'Hide' : 'Show'}
          </button>
        }
      >
        <span className="text-muted tabular-nums">{what}</span>
      </Row>
      <Unfold open={open}>
        <pre className="max-h-96 overflow-auto border-b border-border py-2 text-xs whitespace-pre-wrap text-fg">{children}</pre>
      </Unfold>
    </>
  );
}

function FileBody({ agent, path }: { agent: string; path: string }) {
  const text = useRead('file.read', { agent, path }).data?.text;
  return text === undefined ? <span className="text-muted">Loading…</span> : <>{text}</>;
}

export function AgentSchedules({ agent }: { agent: string }) {
  const list = useRead('schedules.list', { agent }).data?.schedules ?? [];
  if (!list.length) return null;
  return (
    <Section title="Schedules">
      {list.map((s) => (
        <Row key={s.id} label={named(<Clock size={14} />, s.sentence ?? <span className="font-mono">{s.cron}</span>)}>
          <span className="truncate text-fg">{s.message.split('\n')[0]}</span>
        </Row>
      ))}
    </Section>
  );
}

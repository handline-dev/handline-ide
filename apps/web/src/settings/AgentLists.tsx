// An agent page's read-only lists: its MCP servers, its and its project rules (each with Show, the text under its row).
import { Unfold } from '#src/ui/Grow.tsx';
import { useAgentContext, useRead } from '@handline/app-data';
import { Plug, ScrollText } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { count } from '@handline/app-core/shared';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';

const named = (name: string) => <span className="block truncate">{name}</span>;

export function McpServers({ agent }: { agent: string }) {
  const servers = useRead('agent.get', { agent }).data?.mcp_servers ?? [];
  if (!servers.length) return null;
  return (
    <Section title="MCP servers" icon={<Plug size={16} />}>
      {servers.map((s) => (
        <Row key={s.name} label={named(s.name)}>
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
    <Section title="Rules" icon={<ScrollText size={16} />}>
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
        label={named(name)}
        end={
          <button type="button" {...keep} aria-expanded={open} onClick={toggle} className="text-accent hover:text-fg">
            {open ? 'Hide' : 'Show'}
          </button>
        }
      >
        <span className="text-muted tabular-nums">{what}</span>
      </Row>
      <Unfold open={open}>
        <pre className="max-h-96 overflow-auto px-4 py-2 text-xs whitespace-pre-wrap text-fg">{children}</pre>
      </Unfold>
    </>
  );
}

function FileBody({ agent, path }: { agent: string; path: string }) {
  const text = useRead('file.read', { agent, path }).data?.text;
  return text === undefined ? <span className="text-muted">Loading…</span> : <>{text}</>;
}

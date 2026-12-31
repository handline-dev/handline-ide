// land.handoff as the daemon answers it: the command hl runs before an agent hands a task on, the handoff_check of the task's workspace
// when the task goes to its land_by agent, '' for none. The fake keeps no screen checks, so none holds one open.
import { badRequest, refused } from '#src/errors.ts';
import type { Conn } from '#src/conn.ts';
import type { ModuleHost } from '#src/modules.ts';
import { identOf } from '#src/names.ts';
import { hiredFrom } from '#src/tempview.ts';

export function landHandoff(d: ModuleHost, c: Conn, p: Record<string, unknown>): { command: string } {
  if (c.role !== 'agent') throw refused({ gate: 'role', reason: `land.handoff is for agent only; this caller is ${c.role}` });
  const agent = String(p.agent);
  if (agent !== c.caller.key) throw refused({ gate: 'not_self', reason: `"${agent}" is not this session's agent` });
  const to = String(p.to);
  if (!to.trim()) throw badRequest('to is text and not empty', 'to');
  return { command: checkFor(d, { agent, task: Number(p.task), to: agentNamed(d, agent, to) }) };
}

// The agent `word` names for `caller`, `to` being a who as task.handoff takes it: a key, an agent of the caller's workspace,
// "workspace/agent", a workspace (its lead), a name only one agent has, in the daemon's order. Any other word goes on as sent.
function agentNamed(d: ModuleHost, caller: string, word: string): string {
  if (d.sessions.get(word)) return word;
  const spaces = d.spaces.list();
  const agents = [...d.sessions].map(([key, s]) => {
    const ident = identOf(key, hiredFrom(d.sessions, key));
    return { ...ident, name: s.renamed ?? ident.name };
  });
  const own = identOf(caller, hiredFrom(d.sessions, caller)).workspace;
  const spaceName = (key: string) => spaces.find((w) => w.key === key)?.name;
  const sameName = agents.filter((a) => a.name === word);
  return (
    sameName.find((a) => a.workspace === own)?.key ??
    agents.find((a) => `${spaceName(a.workspace)}/${a.name}` === word)?.key ??
    spaces.find((w) => w.name === word)?.lead ??
    (sameName.length === 1 ? sameName[0].key : word)
  );
}

function checkFor(d: ModuleHost, { agent, task, to }: { agent: string; task: number; to: string }): string {
  const holder = d.tasks.all().find((t) => t.id === task)?.to;
  if (!holder || !d.tasks.isAgent(holder)) return '';
  const workspaceOf = (key: string) => identOf(key, hiredFrom(d.sessions, key)).workspace;
  const workspace = workspaceOf(holder);
  if (!d.spaces.list().some((w) => w.key === workspace)) return '';
  const { rules } = d.rules.rules({ workspace }) as { rules: { key: string; value: unknown }[] };
  const rule = (key: string) => String(rules.find((r) => r.key === key)?.value ?? '');
  const landBy = rule('land_by');
  // A temp not at work on this task stands for the agent it was hired from, as the daemon's TakesTask.
  const dest = (d.sessions.get(to)?.fx.task?.id !== task && hiredFrom(d.sessions, to)) || to;
  return landBy && dest === landBy && agent !== landBy ? rule('handoff_check') : '';
}

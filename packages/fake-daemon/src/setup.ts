// The fake daemon's Bring your setup card (setup.scan, setup.bring) and the team cases a lead reads before proposing (team.cases),
// as go/internal/adminwrites/setupadmin.go and go/internal/reads/teamcases.go answer them, over a made-up ~/.claude and ~/.codex.
import type { Methods } from '@handline/contract';
import { badRequest, Failure } from '#src/errors.ts';

type Kind = Methods['setup.scan']['result']['kinds'][number];
type Item = Kind['items'][number];
type Case = Methods['team.cases']['result']['cases'][number] & { text: string };

/** An item as the daemon finds it; `key` is what its id names when that is not the name (a file, a rule with its list, a hook's event and digest). */
const item = (kind: Kind['kind'], name: string, more: Partial<Item> & { key?: string } = {}): Item & { kind: Kind['kind'] } => {
  const { key = name, ...rest } = more;
  const from = rest.from ?? 'claude';
  return {
    kind,
    id: `${kind}:${from}:${key}`,
    name,
    from,
    detail: '',
    ticked: true,
    needs_key: false,
    keys: [],
    same_name: false,
    ...rest,
  };
};

/** What the person's own folders hold, in the card's order. */
const FOUND = [
  item('instructions', 'CLAUDE.md'),
  item('instructions', 'AGENTS.md', { from: 'codex' }),
  item('skills', 'release-notes'),
  item('skills', 'db-migrate'),
  item('skills', 'review', { ticked: false, same_name: true }),
  item('commands', 'fix-issue', { key: 'fix-issue.md' }),
  item('commands', 'deploy', { from: 'codex', key: 'deploy.md' }),
  item('subagents', 'code-reviewer', { key: 'code-reviewer.md' }),
  item('subagents', 'test-writer', { key: 'test-writer.md' }),
  item('plugins', 'frontend-design'),
  item('permissions', 'Bash(pnpm test:*)', { detail: 'allow', key: 'allow Bash(pnpm test:*)' }),
  item('permissions', 'Bash(rm -rf:*)', { detail: 'deny', key: 'deny Bash(rm -rf:*)' }),
  item('mcp_servers', 'github', { detail: 'npx' }),
  item('mcp_servers', 'linear', { detail: 'https://mcp.linear.app', ticked: false, needs_key: true, keys: ['LINEAR_API_KEY'] }),
  item('hooks', 'prettier', { detail: 'PostToolUse', ticked: false, key: 'PostToolUse 3f9a1c0b7e22' }),
];

/** By name, as the daemon lists them. */
const CASES: Case[] = [
  {
    name: 'solo-builder',
    title: 'One builder and a tester',
    line: 'One repository, one agent that builds and one that writes the tests for it.',
    text: '# One builder and a tester\n\nOne repository, one agent that builds and one that writes the tests for it.\n\n## The work\nA side project worked on in the evenings.',
  },
  {
    name: 'two-repos',
    title: 'Two repos, one reviewer',
    line: 'Two repositories with daily fixes, and a reviewer that reads each change.',
    text: '# Two repos, one reviewer\n\nTwo repositories with daily fixes, and a reviewer that reads each change.\n\n## The work\nA web app and its API, fixed every day.',
  },
];

const ITEMS_HINT = 'items is a list of the ids setup.scan answered';

export class FakeSetup {
  /** The ids brought so far: a later scan leaves them out. */
  private brought = new Set<string>();
  private recentAsks: () => boolean;
  /** The tools whose folders this Mac has: null for both, an empty list for neither. A test or a seed sets it. */
  tools: readonly string[] | null = null;

  constructor(recentAsks: () => boolean) {
    this.recentAsks = recentAsks;
  }

  owns = (method: string): boolean => method === 'setup.scan' || method === 'setup.bring' || method === 'team.cases';

  call(method: string, p: Record<string, unknown>, ok: (said: string, extra?: object) => object): unknown {
    if (method === 'team.cases') return cases(p);
    if (method === 'setup.scan') return { kinds: this.scan(), recent_asks: this.recentAsks() };
    const ids = p.items;
    if (!Array.isArray(ids) || !ids.length || !ids.every((id) => typeof id === 'string' && id)) throw badRequest(ITEMS_HINT, 'items');
    const open = FOUND.filter((f) => ids.includes(f.id) && !f.same_name && !this.brought.has(f.id));
    for (const f of open) this.brought.add(f.id);
    return ok(`brought ${open.length} of your setup into Handline`, {
      brought: open.map((f) => f.id),
      keys: [...new Set(open.flatMap((f) => f.keys))],
    });
  }

  private scan(): Kind[] {
    const kinds: Kind[] = [];
    for (const { kind, ...it } of FOUND) {
      if (this.brought.has(it.id) || (this.tools && !this.tools.includes(it.from))) continue;
      let k = kinds.find((x) => x.kind === kind);
      if (!k) {
        k = { kind, count: 0, items: [] };
        kinds.push(k);
      }
      k.items.push({ ...it, keys: [...it.keys] });
      if (!it.same_name) k.count++;
    }
    return kinds.filter((k) => k.count > 0); // a kind with nothing left to bring is left out, as the daemon does
  }
}

function cases(p: Record<string, unknown>): Methods['team.cases']['result'] {
  if (p.name === undefined || p.name === null) return { cases: CASES.map(({ text: _, ...c }) => c) };
  if (typeof p.name !== 'string') throw badRequest('name is a string', 'name');
  const c = CASES.find((x) => x.name === p.name);
  if (!c) throw new Failure('not_found', `no team case ${p.name}: hl team cases lists them`, { what: 'case', name: p.name });
  return { cases: [{ ...c }] };
}

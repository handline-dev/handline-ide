// The fake daemon's Bring your setup card (setup.scan, setup.bring) and the team templates a lead reads before proposing (team.templates),
// as go/internal/adminwrites/setupadmin.go and go/internal/reads/teamtemplates.go answer them, over a made-up ~/.claude and ~/.codex.
import type { Methods } from '@handline/contract';
import { badRequest, Failure } from '#src/errors.ts';
import type { FakeAdmin } from '#src/admin.ts';
import type { FakeWorkspaces } from '#src/workspaces.ts';

type Kind = Methods['setup.scan']['result']['kinds'][number];
type Item = Kind['items'][number];
type Templates = Methods['team.templates']['result'];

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

const schedule = {
  id: '9756e76d02',
  cron: '0 9 * * 1-5',
  sentence: 'Every weekday at 09:00',
  message: "Check last night's failed tests on main.",
};
const lead = {
  job: 'lead',
  title: 'Coordinator',
  name: '',
  owns: 'The front door: every request comes here',
  does: 'Takes every request, splits it into tasks and hands each to whoever it fits.',
  does_not: 'Build large things itself',
  work_from: 'person' as const,
  schedules: [],
};
const builder = {
  job: 'builder',
  title: 'Builder',
  name: '',
  owns: 'Changes in its part of the code',
  does: 'Fixes and features in its part of the code, each one tested and reviewed before it lands.',
  does_not: 'Decide what a screen should be',
  work_from: 'lead' as const,
  schedules: [schedule],
};

/** What team.suggest answers for any workspace: the folders show a web app and a Go backend. */
const SUGGESTION: Methods['team.suggest']['result'] = {
  template: 'web-product',
  why: 'Web · Backend · 2 repos · you use a review subagent',
  facts: [
    { tag: 'backend', folders: 2 },
    { tag: 'web', folders: 1 },
  ],
};

/** A small catalogue of the daemon's shape: two of its teams and their two jobs. */
const TEMPLATES: Templates = {
  tags: [
    { key: 'web', label: 'Web', facet: 'make' },
    { key: 'backend', label: 'Backend', facet: 'make' },
    { key: 'builds', label: 'Builds', facet: 'work' },
    { key: 'solo', label: 'Solo', facet: 'size' },
    { key: 'small-team', label: 'Small team', facet: 'size' },
  ],
  teams: [
    {
      key: 'solo-app',
      picture: 'solo-app',
      title: 'Solo app',
      line: "One person's app, built by a coordinator and one builder. The smallest team that works.",
      text: 'The default when nothing else fits.',
      tags: ['web', 'builds', 'solo'],
      agents: [lead, builder],
      plan: { vendor: 'claude', key: 'pro', name: 'Claude Pro', usd_month: 20, load_pct: 62 },
    },
    {
      key: 'web-product',
      picture: 'web-product',
      title: 'Web product',
      line: 'A web app and the service behind it, built and shipped every day.',
      text: 'A small web product with a site and a service behind it.',
      tags: ['web', 'builds', 'small-team'],
      agents: [lead, { ...builder, name: 'web' }, { ...builder, name: 'api' }],
      plan: { vendor: 'claude', key: 'max', name: 'Claude Max', usd_month: 100, load_pct: 26 },
    },
  ],
  jobs: [lead, builder].map((a) => ({
    key: a.job,
    title: a.title,
    does: a.does,
    work_from: a.work_from,
    owns: a.owns,
    does_not: a.does_not,
    size: 'large' as const,
    effort: 'medium',
    tags: [],
    schedules: a.schedules,
    role: `You are the ${a.title.toLowerCase()}.`,
  })),
};

interface Host {
  admin: Pick<FakeAdmin, 'recentAsks'>;
  spaces: Pick<FakeWorkspaces, 'list'>;
}

const ITEMS_HINT = 'items is a list of the ids setup.scan answered';

export class FakeSetup {
  /** The ids brought so far: a later scan leaves them out. */
  private brought = new Set<string>();
  private host: Host;
  /** The tools whose folders this Mac has: null for both, an empty list for neither. A test or a seed sets it. */
  tools: readonly string[] | null = null;

  constructor(host: Host) {
    this.host = host;
  }

  owns = (method: string): boolean =>
    method === 'setup.scan' || method === 'setup.bring' || method === 'team.templates' || method === 'team.suggest';

  call(method: string, p: Record<string, unknown>, ok: (said: string, extra?: object) => object): unknown {
    if (method === 'team.templates') return TEMPLATES;
    if (method === 'team.suggest') {
      const who = String(p.workspace ?? '');
      if (!this.host.spaces.list().some((w) => w.name === who))
        throw new Failure('not_found', `no workspace ${who}`, { what: 'workspace', name: who });
      return SUGGESTION;
    }
    if (method === 'setup.scan') return { kinds: this.scan(), recent_asks: this.host.admin.recentAsks() };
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

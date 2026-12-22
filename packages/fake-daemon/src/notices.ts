// One notice of each kind on the for_you topic, as the daemon writes them, so the desktop and the phone have one of each to show.
import type { Notice, Proposal } from '@handline/contract';
import { AGENTS } from '#src/fixtures.ts';
import { identOf, OWNER, segment } from '#src/names.ts';
import type { FakeProposals } from '#src/proposals.ts';
import { givesValue } from '#src/secret-asks.ts';

const [BUILD, ARCHITECT] = [AGENTS[0].name, AGENTS[1].name];

type Emit = (topic: 'for_you', type: string, f: { title?: string; data?: Record<string, unknown> }) => void;

const NOTICES: {
  item?: { kind: string; id: string; task: number | null; agent: string | null; need: string };
  count: number;
  notice: Notice;
}[] = [
  {
    item: { kind: 'task', id: '41', task: 41, agent: ARCHITECT, need: 'decision' },
    count: 2,
    notice: { id: 'task:41', kind: 'decide', title: 'Decide · handline', body: 'architect: Pick the chat tab layout', silent: false },
  },
  {
    item: { kind: 'task', id: '42', task: 42, agent: BUILD, need: 'approval' },
    count: 3,
    notice: { id: 'task:42', kind: 'review', title: 'Approve · handline', body: 'term-build: One board on every device', silent: false },
  },
  {
    item: { kind: 'machine', id: 'login:account2', task: null, agent: null, need: 'alert' },
    count: 3, // an alert is in no count
    notice: {
      id: 'machine:login:account2',
      kind: 'by_hand',
      title: 'Do by hand · Mac mini',
      body: 'Claude account2 needs logging in',
      silent: false,
    },
  },
  {
    count: 3,
    notice: { id: 'task:43', kind: 'done', title: 'Done · handline', body: 'architect: Draft the web chat tab plan', silent: true },
  },
];

export function proposalNotice(proposal: Proposal): Notice {
  const id = `proposal:${proposal.id}`;
  if (proposal.kind === 'preferences') return { id, kind: 'review', title: 'Review your preferences', body: '', silent: false };
  const requester = proposal.requested_by || proposal.agent;
  const where = requester === OWNER ? '' : ` · ${segment(requester)}`;
  const what = proposal.kind === 'run' ? 'a command' : 'a change';
  const needsDetails =
    proposal.kind === 'context' ||
    (proposal.kind === 'secret' && givesValue(proposal)) ||
    // Secrets are proposed alone. The fake's bundle steps carry only the kind, so omit the subject for any such fixture.
    (proposal.kind === 'bundle' && proposal.changes?.some((step) => step.kind === 'context' || step.kind === 'secret'));
  return {
    id,
    kind: 'allow',
    title: `Allow ${what}${where}`,
    body: requester === OWNER ? '' : identOf(requester).name,
    silent: false,
    ...(proposal.state === 'open' && !needsDetails && { subject: proposal.subject }),
  };
}

export function seedNotices(emit: Emit, at: string, proposals: FakeProposals): void {
  proposals.raise(
    {
      id: 11,
      kind: 'run',
      agent: BUILD,
      requested_by: BUILD,
      title: 'Check the working tree',
      diff: 'run: git status --short',
      run: { command: 'git status --short', cwd: '/work', risks: [], secrets: [] },
    },
    1,
  );
  NOTICES.forEach(({ item, count, notice }) => {
    if (!item) {
      emit('for_you', 'for_you.notice', { title: notice.body, data: { notice, count } });
      return;
    }
    emit('for_you', 'for_you.opened', {
      title: notice.body,
      data: { item: { ...item, title: notice.body, since: at }, count, notice },
    });
  });
}

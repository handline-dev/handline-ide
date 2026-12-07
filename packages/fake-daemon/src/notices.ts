// One notice of each kind on the for_you topic, as the daemon writes them, so the desktop and the phone have one of each to show.
import type { Notice } from '@handline/contract';
import { AGENTS } from '#src/fixtures.ts';

const [BUILD, ARCHITECT] = [AGENTS[0].name, AGENTS[1].name];

type Emit = (topic: 'for_you', type: string, f: { title?: string; data?: Record<string, unknown> }) => void;

const NOTICES: { item?: { kind: string; id: string; agent: string | null; asks: string }; notice: Notice }[] = [
  {
    item: { kind: 'proposal', id: '11', agent: BUILD, asks: 'allow' },
    notice: {
      id: 'proposal:11',
      kind: 'allow',
      title: 'Allow a command · handline',
      body: 'term-build: Feedback endpoint: make the in-app note arrive',
      silent: false,
    },
  },
  {
    item: { kind: 'task', id: '41', agent: ARCHITECT, asks: 'decide' },
    notice: { id: 'task:41', kind: 'decide', title: 'Decide · handline', body: 'architect: Pick the chat tab layout', silent: false },
  },
  {
    item: { kind: 'task', id: '42', agent: BUILD, asks: 'review' },
    notice: { id: 'task:42', kind: 'review', title: 'Review · handline', body: 'term-build: One board on every device', silent: false },
  },
  {
    item: { kind: 'machine', id: 'login:account2', agent: null, asks: 'do' },
    notice: {
      id: 'machine:login:account2',
      kind: 'by_hand',
      title: 'Do by hand · Mac mini',
      body: 'Claude account2 needs logging in',
      silent: false,
    },
  },
  { notice: { id: 'task:43', kind: 'done', title: 'Done · handline', body: 'architect: Draft the web chat tab plan', silent: true } },
];

export function seedNotices(emit: Emit, at: string): void {
  NOTICES.forEach(({ item, notice }, i) => {
    if (!item) {
      emit('for_you', 'for_you.notice', { title: notice.body, data: { notice, count: i } });
      return;
    }
    emit('for_you', 'for_you.opened', {
      title: notice.body,
      data: { item: { ...item, title: notice.body, since: at }, count: i + 1, notice },
    });
  });
}

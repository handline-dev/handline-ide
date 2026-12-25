import type { Event } from '@handline/client';
import { KINDS, type NoticeKind } from '#src/notices/schedule.ts';

/** The daemon's notice, shown as written, and where a click on it goes. */
export interface Notice {
  id: string;
  title: string;
  body: string;
  silent: boolean;
  /** What the notice asks of the person (the daemon's switch it is under); null when it says none. */
  kind: NoticeKind | null;
  target: { screen: string; id: string } | null;
}

const str = (v: unknown): string | null => (typeof v === 'string' ? v : null);

/** Where the item opens: a task or a proposal by its number, a prompt at its agent, a login in Usage, any other machine item in Settings > Devices. */
function targetOf(id: string, agent: string | null): Notice['target'] {
  const [kind, rest] = [id.slice(0, id.indexOf(':')), id.slice(id.indexOf(':') + 1)];
  if (kind === 'task') return { screen: 'task', id: rest };
  if (kind === 'proposal') return { screen: 'proposals', id: rest };
  if (kind === 'machine') return rest.startsWith('login:') ? { screen: 'usage', id: '' } : { screen: 'devices', id: '' };
  return agent ? { screen: 'agent', id: agent } : null;
}

/** The notice a for_you.opened or for_you.notice event carries, or null. */
export function noticeOf(e: Event): Notice | null {
  if (e.topic !== 'for_you' || (e.type !== 'for_you.opened' && e.type !== 'for_you.notice')) return null;
  const n = e.data.notice as Record<string, unknown> | undefined;
  const id = str(n?.id);
  const title = str(n?.title);
  if (!n || !id || !title) return null;
  const item = e.data.item as { agent?: unknown } | undefined;
  return {
    id,
    title,
    body: str(n.body) ?? '',
    silent: n.silent === true,
    kind: KINDS.find((k) => k === n.kind) ?? null,
    target: targetOf(id, str(item?.agent) ?? e.agent),
  };
}

/** The notice id a for_you.closed event takes down, or null. */
export const withdrawOf = (e: Event): string | null => (e.topic === 'for_you' && e.type === 'for_you.closed' ? str(e.data.withdraw) : null);

/** The dock / taskbar badge text for an unread count: empty clears it. */
export const badgeText = (unread: number): string => (unread <= 0 ? '' : unread > 99 ? '99+' : String(unread));

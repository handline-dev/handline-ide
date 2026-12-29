// What the next message of a chat answers: a message, or one of the agent's own replies in its transcript.
import type { ChatRow } from '@handline/app-core/chat';

export interface Reply {
  kind: 'message' | 'item';
  id: number;
  text: string;
}

/** The send fields that put a message under the one it answers. A command goes as typed, so it answers nothing. */
export function replyFields(to: Reply | null, body: string): { parent?: number; parent_item?: number } {
  if (!to || body.startsWith('!')) return {};
  return to.kind === 'message' ? { parent: to.id } : { parent_item: to.id };
}

/** Where the message `to` names is drawn in the list, a reply folded into a turn's steps at those; -1 when it is not there. */
export const rowOf = (rows: readonly ChatRow[], to: Pick<Reply, 'kind' | 'id'>): number =>
  rows.findIndex((r) => {
    if ('events' in r) return false;
    if (to.kind === 'message') return r.kind === 'message' && r.id === to.id;
    return r.kind === 'item' ? r.item.id === to.id : r.kind === 'record' && r.items.some((i) => i.id === to.id);
  });

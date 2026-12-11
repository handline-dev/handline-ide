// The chat writes as cache edits. A send shows its row at once and, if refused, keeps it as `failed` with its text, so nothing typed is lost;
// a refused one is put back.
import type { ChatMessage, Receipt } from '@handline/client';
import { knownAttachments } from '#src/attachments.ts';
import { why } from '#src/errors.ts';
import { edit, mapPages, type Ctx, type Pages } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import { forgetOperation, laterReceipt, rememberOperation, type SendTask } from '#src/send-ops.ts';
import { patchMessage, type MsgPage, type TrPage } from '#src/chat-events.ts';
import type { Patch } from '#src/write-spec.ts';

export function waitingMessage({
  id,
  me,
  agent,
  body,
  now,
  parent = null,
  attachments = [],
  parentItem = null,
  quote,
}: {
  id: number;
  me: string;
  agent: string;
  body: string;
  now: string;
  parent?: number | null;
  attachments?: string[];
  parentItem?: ChatMessage['parent_item'];
  quote?: string;
}): ChatMessage {
  return {
    id,
    at: now,
    state_at: now,
    from: me,
    to: agent,
    state: 'queued',
    landing: 'queued',
    sending_reason: null,
    body,
    delivered_at: null,
    typed_at: null,
    landed_at: null,
    parent,
    ...(parentItem ? { parent_item: parentItem } : {}),
    ...(quote ? { quote } : {}),
    ...(attachments.length ? { attachments: knownAttachments(attachments) } : {}),
    kind: 'message',
    tasks: [],
  };
}

const editAll = (c: Ctx, f: (d: Pages<MsgPage>) => Pages<MsgPage>) =>
  edit<Pages<MsgPage>>({ qc: c.qc, key: qk.resource(c.d, 'chat.messages'), fn: f });

const editChat = (c: Ctx, agent: string, f: (d: Pages<MsgPage>) => Pages<MsgPage>) =>
  edit<Pages<MsgPage>>({ qc: c.qc, key: qk.chatMessages(c.d, agent), fn: f });

const sendParams = (p: never) =>
  p as {
    agent: string;
    body: string;
    parent?: number;
    parent_item?: number;
    quote?: string;
    attachments?: string[];
    delivery?: 'now' | 'queue';
    task?: SendTask;
    request_id?: string;
  };

const quoted = (c: Ctx, agent: string, id: number) =>
  c.qc
    .getQueriesData<Pages<TrPage>>({ queryKey: qk.transcript(c.d, agent) })
    .flatMap(([, d]) => d?.pages.flatMap((page) => page.items) ?? [])
    .find((i) => i.id === id)?.text;

const findRow = (d: Pages<MsgPage>, id: number) => d.pages.flatMap((page) => page.messages).find((m) => m.id === id);
const setReceipt = (c: Ctx, id: number, receipt: Receipt | undefined) =>
  editAll(c, (d) => {
    const row = findRow(d, id);
    const next = laterReceipt(row?.receipt, receipt);
    return row && next && next !== row.receipt ? patchMessage(d, id, { receipt: next }) : d;
  });

export const chatWrites: Record<string, Patch> = {
  // One chunk of an image; the chunks are the caller's loop (attachments.ts), and nothing in the cache changes until chat.send names the image.
  'attachment.put': {},
  'chat.send': {
    touches: (d, p) => [qk.chatMessages(d, sendParams(p).agent)],
    patch: (c, p) => {
      const { agent, body, parent, parent_item, quote, attachments, delivery, task, request_id } = sendParams(p);
      // The quote is the reply's first 300 code points, as the daemon cuts it, read from the transcript the person replied in.
      const text = parent_item == null ? undefined : quoted(c, agent, parent_item);
      const row = waitingMessage({
        id: c.row,
        me: c.me,
        agent,
        body,
        now: c.now,
        parent: parent ?? null,
        attachments,
        parentItem: text == null ? null : { id: parent_item!, text: [...text].slice(0, 300).join('') },
        quote,
      });
      if (request_id) rememberOperation({ row: c.row, op: request_id, delivery, task });
      // Only the chat of the agent it is said to: another agent's chat must not show it.
      editChat(c, agent, (d) => mapPages(d, (page, i) => (i === 0 ? { ...page, messages: [row, ...page.messages] } : page)));
    },
    // The row stays, said to have failed, with the daemon's sentence; Retry and Discard act on it.
    fail: (c, p, e) => {
      editChat(c, sendParams(p).agent, (d) => patchMessage(d, c.row, { state: 'failed', sending_reason: why(e) }));
      return true;
    },
    // The daemon's number replaces the row's, unless its event already put the real message in. A send that gave a task leaves the
    // chat: the daemon lists no task delivery, which draws as its task card.
    reconcile: (c, p, result) => {
      const { agent, request_id, task } = sendParams(p);
      const { request, receipt } = result as { request: number; receipt?: Receipt };
      if (request_id) forgetOperation(request_id);
      editChat(c, agent, (d) => {
        const has = d.pages.some((page) => page.messages.some((m) => m.id === request));
        return mapPages(d, (page) => ({
          ...page,
          messages: page.messages.flatMap((m) => (m.id !== c.row ? [m] : has || task ? [] : [{ ...m, id: request }])),
        }));
      });
      setReceipt(c, request, receipt);
    },
  },
  // A queued message of a structured agent written now: its receipt is the daemon's, and the CLI's echo follows as an event.
  'chat.send_now': {
    reconcile: (c, p, result) => setReceipt(c, (p as { request: number }).request, (result as { receipt?: Receipt }).receipt),
  },
  // Taking back a message that was only queued: it was never written, so it leaves the conversation (a written one is closed, and stays).
  'chat.cancel': {
    reconcile: (c, p) => {
      const { request } = p as { request: number };
      editAll(c, (d) =>
        findRow(d, request)?.receipt?.state === 'queued'
          ? mapPages(d, (page) => ({ ...page, messages: page.messages.filter((m) => m.id !== request) }))
          : d,
      );
    },
  },
};

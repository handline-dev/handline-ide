// The chat writes as cache edits. A send shows its row at once and, if refused, keeps it as `failed` with its text, so nothing typed is lost;
// a refused one is put back.
import type { ChatMessage, Receipt } from '@handline/client';
import { knownAttachments, rememberAttachment } from '#src/attachment-memory.ts';
import { isCommandLine } from '@handline/app-core/shared';
import { classify, sentence } from '#src/errors.ts';
import { edit, type Ctx } from '#src/cache.ts';
import { qk } from '#src/reads.ts';
import {
  forgetOperation,
  laterReceipt,
  leaveMakeFrom,
  makeFiles,
  newOperationId,
  operationNamed,
  operationOf,
  rememberOperation,
  takeDraftTransfer,
  takeMakeFrom,
  transferDrafts,
  type SendTask,
} from '#src/send-ops.ts';
import { mapChat, patchMessage, type ChatPages } from '#src/chat-events.ts';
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

const editAll = (c: Ctx, f: (d: ChatPages) => ChatPages) => edit<ChatPages>({ qc: c.qc, key: qk.resource(c.d, 'chat.page'), fn: f });

const editChat = (c: Ctx, agent: string, f: (d: ChatPages) => ChatPages) =>
  edit<ChatPages>({ qc: c.qc, key: qk.chatPage(c.d, agent), fn: f });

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
    .getQueriesData<ChatPages>({ queryKey: qk.chatPage(c.d, agent) })
    .flatMap(([, d]) => d?.pages.flatMap((page) => page.items) ?? [])
    .find((i) => i.id === id)?.text;

const findRow = (d: ChatPages, id: number) => d.pages.flatMap((page) => page.messages).find((m) => m.id === id);
const setReceipt = (c: Ctx, id: number, receipt: Receipt | undefined) =>
  editAll(c, (d) => {
    const row = findRow(d, id);
    const next = laterReceipt(row?.receipt, receipt);
    return row && next && next !== row.receipt ? patchMessage(d, id, { receipt: next }) : d;
  });

/** Why a message did not go, for a person: a hint that is a terminal command is left out; '' for a lost connection. */
function notSentReason(e: unknown): string {
  const f = classify(e);
  return f.kind === 'refused' && f.hint && isCommandLine(f.hint) ? f.reason : sentence(f);
}

export const chatWrites: Record<string, Patch> = {
  // One chunk of an image; the chunks are the caller's loop (attachments.ts), and nothing in the cache changes until chat.send names the image.
  'attachment.put': {},
  'chat.send': {
    touches: (d, p) => [qk.chatPage(d, sendParams(p).agent)],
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
      if (request_id)
        rememberOperation({
          daemon: c.d,
          op: request_id,
          message: row,
          delivery,
          task,
          attachmentDrafts: takeDraftTransfer(request_id),
          makeFrom: takeMakeFrom(request_id),
        });
      // Only the chat of the agent it is said to: another agent's chat must not show it.
      editChat(c, agent, (d) => mapChat(d, (page, i) => (i === 0 ? { ...page, messages: [...page.messages, row] } : page)));
    },
    // The row takes the files once they are made, so a retry after that sends them as they are.
    ready: async (c, p) => {
      const { agent, request_id } = sendParams(p);
      const from = request_id ? operationNamed(request_id)?.makeFrom : undefined;
      if (from === undefined) return p;
      const attachments = await makeFiles(c.d, from);
      const was = operationNamed(request_id!);
      if (was) {
        rememberOperation({ ...was, makeFrom: undefined, message: { ...was.message, attachments } });
        editChat(c, agent, (d) => patchMessage(d, was.message.id, { attachments }));
      }
      return { ...sendParams(p), attachments: attachments.map((a) => a.id) };
    },
    // Its row says it, with Retry and Discard; with no row (its chat was not read) the error line does.
    asks: (_, c) => c.qc.getQueriesData<ChatPages>({ queryKey: qk.resource(c.d, 'chat.page') }).some(([, d]) => d && findRow(d, c.row)),
    // The row stays, said to have failed, with the daemon's sentence; Retry and Discard act on it. A refused message was not kept, or
    // was taken back, and the daemon never sends its operation again: a retry is a new one. One whose answer was lost may have gone: it keeps its own.
    fail: (c, p, e) => {
      const was = operationOf(c.row);
      const failed = { state: 'failed', sending_reason: notSentReason(e) };
      const refused = classify(e).kind === 'refused';
      if (was) rememberOperation({ ...was, op: refused ? newOperationId() : was.op, message: { ...was.message, ...failed } });
      editChat(c, sendParams(p).agent, (d) => {
        if (findRow(d, c.row) || !was || !refused) return patchMessage(d, c.row, failed);
        // The daemon had numbered it, then took it back: that line leaves by its event, and the person's comes back as failed.
        return mapChat(d, (page, i) => (i === 0 ? { ...page, messages: [...page.messages, { ...was.message, ...failed }] } : page));
      });
      return true;
    },
    // The failed row goes, if its chat was opened since, and its operation is sent as Retry sends it.
    again: (c, p) => {
      const was = operationOf(c.row);
      if (!was) return null;
      was.message.attachments?.forEach(rememberAttachment);
      transferDrafts(was.op, was.attachmentDrafts ?? []);
      leaveMakeFrom(was.op, was.makeFrom);
      editChat(c, sendParams(p).agent, (d) => mapChat(d, (page) => ({ ...page, messages: page.messages.filter((m) => m.id !== c.row) })));
      return { ...sendParams(p), request_id: was.op };
    },
    // The daemon's number replaces the row's, unless its event already put the real message in. A send that gave a task leaves the
    // chat: the daemon lists no task delivery, which draws as its task card.
    reconcile: (c, p, result) => {
      const { agent, request_id, task } = sendParams(p);
      const { request, receipt } = result as { request: number; receipt?: Receipt };
      if (request_id) forgetOperation(request_id);
      editChat(c, agent, (d) => {
        const has = d.pages.some((page) => page.messages.some((m) => m.id === request));
        return mapChat(d, (page) => ({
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
          ? mapChat(d, (page) => ({ ...page, messages: page.messages.filter((m) => m.id !== request) }))
          : d,
      );
    },
  },
};

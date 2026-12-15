// The fake daemon's chat methods: one call checked and answered by the FakeChat store.
import { invalidParams, refused, storeFailure } from '#src/errors.ts';
import type { Attachment, ImagePart, TextPart } from '@handline/contract';
import { ChatFailure, type TaskRows } from '#src/chatstore.ts';
import type { FakeChat } from '#src/chat.ts';

/** Runs a chat call and gives its failure as the JSON-RPC error the daemon sends. */
export function chatCall<T>(fn: () => T): T {
  try {
    return fn();
  } catch (e) {
    if (!(e instanceof ChatFailure)) throw e;
    throw storeFailure(e);
  }
}

/** What a message carries: FakeAttachments.message. */
type Images = (body: string, ids: unknown, task: unknown) => { attachments: Attachment[]; parts?: (TextPart | ImagePart)[] };

/** One chat method. `checkAgent` throws for an agent that does not exist. */
export function chatMethod({
  chat,
  method,
  p,
  person,
  checkAgent,
  ok,
  attachments = { message: () => ({ attachments: [] }) },
  tasks = () => [],
}: {
  chat: FakeChat;
  method: string;
  p: Record<string, unknown>;
  person: string;
  checkAgent: () => unknown;
  ok: (said: string, extra?: object) => object;
  attachments?: { message: Images };
  tasks?: TaskRows;
}): unknown {
  switch (method) {
    case 'chat.messages':
      checkRead(p);
      checkAgent();
      return chat.messagesOf(p);
    case 'chat.transcript':
      checkRead(p);
      checkAgent();
      return chat.transcriptOf(p);
    case 'chat.page':
      checkLimit(p.limit, 200);
      checkAgent();
      return chat.page(p, person, tasks);
    case 'chat.send':
      checkAgent();
      return chatCall(() => ok('Sent.', chat.send(p, person, attachments.message)));
    case 'chat.send_now':
      return chatCall(() => ok('Typed.', chat.sendNow(p)));
    case 'chat.cancel':
      return chatCall(() => {
        chat.cancel(p);
        return ok('Taken back.');
      });
    case 'chat.seen':
      return chatCall(() => {
        chat.seen(p);
        return ok('Seen.');
      });
    case 'chat.seen_all':
      return chatCall(() => {
        chat.seenAll();
        return ok("every agent's messages are marked seen");
      });
    case 'chat.locate':
      checkLimit(p.limit, 200);
      return chatCall(() => chat.locate(p, tasks));
    case 'chat.step':
      checkAgent();
      if (!Number.isInteger(p.item) || (p.item as number) < 1) throw invalidParams('item is an integer', 'item');
      return chatCall(() => chat.step(p));
    case 'chat.search':
      return chat.search(p);
    default:
      throw refused({ gate: 'unsupported', reason: `the fake daemon does not serve ${method}` });
  }
}

/** The limit of a page: a whole number from 1 to `max`, else bad_request naming `limit`. Absent is fine. */
function checkLimit(limit: unknown, max: number): void {
  if (limit !== undefined && !(Number.isInteger(limit) && (limit as number) >= 1 && (limit as number) <= max))
    throw invalidParams(`limit is a whole number from 1 to ${max}`, 'limit');
}

/** The params a chat read checks before it looks for the agent, in the daemon's order: since with before, limit. */
function checkRead(p: Record<string, unknown>): void {
  if (p.before !== undefined && p.since !== undefined) throw invalidParams('before and since are one or the other', 'since');
  checkLimit(p.limit, 200);
}

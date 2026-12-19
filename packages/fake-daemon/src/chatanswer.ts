// A person's plain chat.send to an agent whose open prompt is a question answers it, as prompt.answer {text} does
// (go/internal/chatwrites/question.go): one a call waits on, a hook's or a stream's, in an open session or a seed's inbox.
import type { Actor } from '@handline/contract';
import type { FakeChat } from '#src/chat.ts';
import type { FakeInbox } from '#src/inbox.ts';
import type { Script } from '#src/script.ts';
import { promptsOf, type Session } from '#src/session.ts';
import { refs } from '#src/attachments.ts';
import { deliveryOf } from '#src/delivery.ts';

const unset = (v: unknown) => v === undefined || v === null;

/** The message's id when it answered s's open question; null when the message goes the usual way. */
export function answerQuestion({
  s,
  p,
  person,
  actor,
  chat,
  inbox,
  script,
}: {
  s: Session;
  p: Record<string, unknown>;
  person: string;
  actor: Actor;
  chat: FakeChat;
  inbox: FakeInbox;
  script: Script;
}): number | null {
  const body = typeof p.body === 'string' ? p.body.trim() : '';
  const carries = [p.attachments, p.refs].some((list) => (list as unknown[] | undefined)?.length) || refs(body).length > 0;
  const plain = [p.task, p.parent].every(unset) && !carries;
  deliveryOf(p);
  if (actor.kind === 'agent' || !body || !plain) return null;
  const open = promptsOf(s, inbox)[0];
  const waits = (open?.source === 'hook' || open?.source === 'stream') && (open !== s.prompt || s.open);
  if (open?.kind !== 'question' || !waits) return null;
  script.record({ s, kind: 'key', value: body, actor: actor.name });
  if (open === s.prompt) script.answer(s, null, actor);
  else {
    s.ended = { ...s.ended, [open.id]: { answer_label: 'Answered', answer_by: actor.name } };
    inbox.closePrompt(open.id);
  }
  return chat.answered(s.fx.name, { body, person, prompt: open, by: actor.name });
}

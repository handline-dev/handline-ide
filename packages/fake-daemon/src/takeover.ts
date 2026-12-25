import type { Actor } from '@handline/contract';
import { invalidParams } from '#src/errors.ts';
import type { Script } from '#src/script.ts';
import type { Session } from '#src/session.ts';

/** chats.continue: the note is the daemon's own writing, which the fake does not play, so the takeover is done at once and the agent's row says so. */
export function takeOver({ s, p, script, actor }: { s: Session; p: Record<string, unknown>; script: Script; actor: Actor }): string {
  if (typeof p.chat !== 'string' || !p.chat) throw invalidParams('chat is the id of a chat from hl chats list', 'chat');
  const at = Math.floor(Date.now() / 1000);
  s.fx.lastAction = {
    id: Date.now(),
    kind: 'continue_chat',
    state: 'done',
    stage: 'note',
    said: 'Taking it over',
    started_at: at,
    ended_at: at,
  };
  script.setState(s, s.state, actor);
  return 'Taking it over';
}

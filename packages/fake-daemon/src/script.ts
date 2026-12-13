// What the scripted sessions do with typing: text, raw bytes and keys; the rest is in ScriptCore.
import type { Actor, Caller, Role } from '@handline/contract';
import { badRequest, refused } from '#src/errors.ts';
import { typedParts } from '#src/bytes.ts';
import { ScriptCore, type Host } from '#src/scriptcore.ts';
import type { Session } from '#src/session.ts';
import { refuseTyping } from '#src/owners.ts';

export type { Host };
type Who = { caller: Caller };
const KEYS = new Set(['esc', 'enter', 'up', 'down', 'tab', 'shift-tab', 'ctrl-c', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9']);

export class Script extends ScriptCore {
  input({ s, p, c, actor }: { s: Session; p: Record<string, unknown>; c: Who; actor: Actor }) {
    if (typeof p.text !== 'string') throw badRequest('input needs text', 'text');
    this.gate(s, c);
    if (s.fx.wall) throw refused({ gate: 'wall', reason: 'the account is at its usage limit; typing would only spend quota' });
    if (s.prompt)
      throw refused({
        gate: 'screen_blocker',
        reason: 'a dialog is open, so a typed line would answer it',
        hint: 'use keys or prompt.answer',
      });
    this.record({ s, kind: 'text', value: p.text, actor: actor.name });
    this.control({ s, actor, kind: 'input', text: `${actor.name} typed` });
    s.buffer += p.text;
    if (p.enter !== false) this.submit(s, actor);
    else this.setComposeLine(s);
    return this.accepted('Typed.');
  }

  /** Raw bytes from a terminal client: text is typed, CR is Enter, 0x03 and a lone ESC are the interrupt keys. */
  rawInput({ s, p, c, actor }: { s: Session; p: Record<string, unknown>; c: Who & { role: Role }; actor: Actor }) {
    const bytes = typeof p.data === 'string' ? Buffer.from(p.data, 'base64') : Buffer.alloc(0);
    if (!bytes.length || bytes.length > 16384) throw badRequest('data is 1 to 16384 bytes of base64', 'data');
    refuseTyping(c.role, s);
    if (s.handle) return this.shellInput(s, bytes.toString('utf8'));
    if (s.holder.kind === 'daemon') throw refused({ gate: 'input_holder', reason: 'take the input first: the daemon holds it' });
    this.gate(s, c);
    this.control({ s, actor, kind: 'input', text: `${actor.name} typed` });
    for (const part of typedParts(bytes.toString('utf8'))) {
      if ('key' in part) this.pressKey(s, part.key, actor);
      else {
        this.record({ s, kind: 'text', value: part.text, actor: actor.name });
        s.buffer += part.text;
        this.setComposeLine(s);
      }
    }
    return this.accepted('Typed.');
  }

  /** A shell has no holder and no agent: what is typed shows after its prompt, Enter starts a new prompt line. */
  private shellInput(s: Session, text: string) {
    this.edit(s, () => {
      for (const ch of text) {
        if (ch === '\r') s.lines.push('$ ');
        else s.lines[s.lines.length - 1] += ch;
      }
    });
    return this.accepted('Typed.');
  }

  keys({ s, keys, c, actor }: { s: Session; keys: unknown; c: Who; actor: Actor }) {
    if (!Array.isArray(keys) || !keys.length || !keys.every((k) => KEYS.has(k))) throw badRequest('keys must be named keys', 'keys');
    this.gate(s, c);
    this.control({ s, actor, kind: 'keys', text: `${actor.name} pressed ${keys.join(' ')}` });
    for (const k of keys as string[]) this.pressKey(s, k, actor);
    return this.accepted('Keys sent.');
  }
}

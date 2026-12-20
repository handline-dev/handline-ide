// What the scripted sessions do with typed bytes; the rest is in ScriptCore.
import type { Actor, Caller, Role } from '@handline/contract';
import { badRequest, refused } from '#src/errors.ts';
import { typedParts } from '#src/bytes.ts';
import { ScriptCore, type Host } from '#src/scriptcore.ts';
import type { Session } from '#src/session.ts';
import { refuseTyping } from '#src/owners.ts';

export type { Host };
type Who = { caller: Caller };

export class Script extends ScriptCore {
  /** Raw bytes from a terminal client: text is typed, CR is Enter, 0x03 and a lone ESC are the interrupt keys. */
  rawInput({ s, p, c, actor }: { s: Session; p: Record<string, unknown>; c: Who & { role: Role }; actor: Actor }) {
    const bytes = typeof p.data === 'string' ? Buffer.from(p.data, 'base64') : Buffer.alloc(0);
    if (!bytes.length || bytes.length > 16384) throw badRequest('data is 1 to 16384 bytes of base64', 'data');
    refuseTyping(c.role, s);
    if (s.handle) return this.shellInput(s, bytes.toString('utf8'));
    if (s.holder.kind === 'daemon') throw refused({ gate: 'input_holder', reason: 'take the input first: the daemon holds it' });
    this.gate(s, c);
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
    let exited = false;
    this.edit(s, () => {
      for (const ch of text) {
        exited = ch === '\r' && !s.run && s.lines.at(-1)?.trim() === '$ exit';
        if (exited) break;
        if (ch === '\r') s.lines.push('$ ');
        else s.lines[s.lines.length - 1] += ch;
      }
    });
    if (exited) this.closeShell(s.handle!); // a plain shell whose shell exited: its window is gone
    return this.accepted('Typed.');
  }
}

// An agent's settings, as setting.set writes them at an agent.
import { badRequest, refused } from '#src/errors.ts';
import type { Actor } from '@handline/contract';
import type { Conn } from '#src/conn.ts';
import type { Script } from '#src/script.ts';
import type { Session } from '#src/session.ts';
import { regDefault } from '#src/settingsreg.ts';
import { HELD, hiredFrom } from '#src/tempview.ts';
import { toolMove } from '#src/toolmodels.ts';

/** What a new session starts with: every value a string, as an agent's settings keep it. */
export const defaultSettings = (model: string, effort: string): Record<string, string> => ({
  model,
  effort,
  repo: '',
  browser: 'off',
  context_k: '300',
  sandbox: 'on',
  sandbox_allow: '',
  mode: '', // none of its own: the registry's default
  session_mode: '',
  look: '', // the daemon gives one (looks.ts)
});

/** The keys an agent may change on itself; the rest are the founder's. */
export const OWN_KEYS = new Set(['model', 'effort', 'context_k', 'look']);
const ONE_OF: Record<string, string[]> = {
  effort: ['low', 'medium', 'high', 'xhigh', 'max'],
  sandbox: ['on', 'off'],
  browser: ['off', 'chrome'],
  mode: ['default', 'auto', 'acceptEdits', 'plan'],
};
const SESSION_MODES = ['terminal', 'chat'];
const WHOLE = new Set(['context_k']);
/** One line of sandbox_allow: `<day> <kind> <value>`, as the daemon checks it (go/data/team/sandbox.go). */
const LABEL = '[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?';
const ENTRY = new RegExp(
  `^\\d{4}-\\d{2}-\\d{2} (host (\\*\\.)?(${LABEL}\\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?|command [^*\\s][^\\n]{0,299}|write (/|~/)[^\\n]+|cert)$`,
);

function check(key: string, v: unknown): string {
  if (typeof v !== 'string') throw badRequest(`${key} takes a string`, key);
  if (!(key in defaultSettings('', ''))) throw badRequest(`${key} is not an agent setting`, key);
  if (key === 'session_mode') {
    if (v && !SESSION_MODES.includes(v)) throw badRequest(`session_mode must be one of ${SESSION_MODES.join(', ')}`, key);
    return v;
  }
  if (ONE_OF[key] && !ONE_OF[key].includes(v)) throw badRequest(`${key} is one of ${ONE_OF[key].join(', ')}`, key);
  if (WHOLE.has(key) && !/^[0-9]*$/.test(v)) throw badRequest(`${key} is a whole number`, key);
  if (key === 'context_k' && !v) throw badRequest('context_k is a whole number', key);
  if (key === 'model' && !v.trim()) throw badRequest('model is not empty', key);
  if (key === 'sandbox_allow' && v.split('\n').some((l) => l.trim() && !ENTRY.test(l.trim())))
    throw badRequest('sandbox_allow is one entry per line: <day> <host|command|write|cert> <value>', key);
  return v;
}

/** The settings s runs with: a temp's are its agent's but for those it holds itself. */
export function settingsOf(sessions: Map<string, Session>, s: Session): Session['settings'] {
  const of = sessions.get(hiredFrom(sessions, s.fx.name));
  if (!of) return s.settings;
  const its = Object.entries(of.settings).filter(([k]) => !HELD.includes(k));
  const own = Object.entries(s.settings).filter(([k]) => HELD.includes(k));
  return Object.fromEntries([...its, ...own]);
}

/** setting.set of an agent's own field (look aside, which the registry keeps): its settings keep it as text. */
export function setAgentField(h: {
  s: Session;
  /** Whose settings keep it: s, or the agent s was hired from (keeperOf). */
  keeper: Session;
  caller: Conn['caller'];
  actor: Actor;
  script: Script;
  key: string;
  value: unknown;
  /** The tools the agent may move to (agent.options tools); a model of another refuses. */
  tools?: string[];
}): void {
  const { s, keeper, caller, actor, script, key } = h;
  if (caller.kind === 'agent' && !OWN_KEYS.has(key))
    throw refused({
      gate: 'founder',
      reason: `${key} widens what an agent may do, which takes the founder's OK: ask with \`hl propose settings ${key}=<value> --agent ${s.fx.name} --why "..."\``,
    });
  const v = h.value === null ? (regDefault(key) ?? defaultSettings('', '')[key]) : h.value; // a reset: the registry's default
  let text = String(v);
  if (typeof v === 'boolean') text = v ? 'on' : 'off';
  const checked = key === 'mode' && h.value === null ? '' : check(key, text); // a mode's reset leaves none of its own
  if (key === 'model') {
    const own = s.settings.vendor ?? 'claude';
    const move = toolMove(text, own, h.tools ?? [own]);
    if ('refusal' in move) throw refused({ gate: '', reason: `not saved: ${move.refusal}` });
    s.settings = { ...s.settings, vendor: move.to }; // the tool goes with the model, in the same write
  }
  keeper.settings = { ...keeper.settings, [key]: checked };
  if (key === 'model' && s.state !== 'running') s.fx.model = text; // a working agent takes it when the work ends
  script.control({ s, actor, kind: 'setting.set', text: `${actor.name} set ${key}` });
}

/** An agent's own field, as setting.set takes it at an agent. */
export const isAgentField = (key: string) => key !== 'look' && key in defaultSettings('', '');

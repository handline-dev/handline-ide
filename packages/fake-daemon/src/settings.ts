// An agent's settings, as setting.set writes them at an agent.
import { SETTINGS, type RegistryKey } from '@handline/contract';
import { badRequest, refused } from '#src/errors.ts';
import type { Conn } from '#src/conn.ts';
import type { Session } from '#src/session.ts';
import { regDefault, regTakes } from '#src/settingsreg.ts';
import { HELD, hiredFrom } from '#src/tempview.ts';
import { effortFor, toolMove, type EffortDefaults } from '#src/toolmodels.ts';

/** What a new session starts with: every value a string, as an agent's settings keep it. */
export const defaultSettings = (model: string, effort: string): Record<string, string> => ({
  model,
  effort,
  repo: '',
  browser: SETTINGS.browser.default,
  context_k: String(SETTINGS.context_k.default),
  sandbox: 'on',
  sandbox_allow: '',
  mode: '', // none of its own: the registry's default
  session_mode: '',
  look: '', // the daemon gives one (looks.ts)
});

/** One line of sandbox_allow: `<day> <kind> <value>`, as the daemon checks it (go/data/team/sandbox.go). */
const LABEL = '[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?';
const ENTRY = new RegExp(
  `^\\d{4}-\\d{2}-\\d{2} (host (\\*\\.)?(${LABEL}\\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?|command [^*\\s][^\\n]{0,299}|write (/|~/)[^\\n]+|cert)$`,
);

/** text as the registry's kind for key: a bool's on or off, an int's digits; undefined when it reads as neither. */
function typed(key: RegistryKey, text: string): unknown {
  const kind = SETTINGS[key].kind;
  if (kind === 'bool') return text === 'on' ? true : text === 'off' ? false : undefined;
  if (kind === 'int') return /^[0-9]+$/.test(text) ? Number(text) : undefined;
  return text;
}

function check(key: string, v: unknown): string {
  if (typeof v !== 'string') throw badRequest(`${key} takes a string`, key);
  if (!(key in defaultSettings('', '')) || !Object.hasOwn(SETTINGS, key)) throw badRequest(`${key} is not an agent setting`, key);
  const d = SETTINGS[key as RegistryKey];
  const none = v === '' && (key === 'session_mode' || key === 'mode'); // none of its own: the wider scope's
  if (!none && !regTakes(key, typed(key as RegistryKey, v)))
    throw badRequest(
      'choices' in d
        ? `${key} is one of ${d.choices.join(', ')}`
        : `${key} takes ${d.kind === 'int' ? 'a whole number' : `a ${d.kind} value`}`,
      key,
    );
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
  key: string;
  value: unknown;
  defaults: EffortDefaults;
  /** The tools the agent may move to (agent.options tools); a model of another refuses. */
  tools?: string[];
}): void {
  const { s, keeper, key } = h;
  const v = h.value === null ? (regDefault(key) ?? defaultSettings('', '')[key]) : h.value; // a reset: the registry's default
  let text = String(v);
  if (typeof v === 'boolean') text = v ? 'on' : 'off';
  const checked = key === 'mode' && h.value === null ? '' : check(key, text); // a mode's reset leaves none of its own
  if (key === 'model') {
    const own = s.settings.vendor ?? 'claude';
    const move = toolMove(text, own, h.tools ?? [own]);
    if ('refusal' in move) throw refused({ gate: '', reason: `not saved: ${move.refusal}` });
    s.settings = { ...s.settings, vendor: move.to }; // the tool goes with the model, in the same write
    const effort = effortFor(checked, keeper.settings.effort, h.defaults);
    keeper.settings = { ...keeper.settings, model: checked, effort };
    if (s.state !== 'running') s.fx.model = text; // a working agent takes it when the work ends
    return;
  }
  keeper.settings = { ...keeper.settings, [key]: checked };
}

/** An agent's own field, as setting.set takes it at an agent. */
export const isAgentField = (key: string) => key !== 'look' && key in defaultSettings('', '');

const OR_COMMENT = " (--comment <id> names the owner's comment on your task that orders it)";

/** setting.set from an agent, at any scope: refused with gate founder, as the live daemon refuses it before any write. */
export function refuseAgentSetting(caller: Conn['caller'], p: Record<string, unknown>): void {
  if (caller.kind !== 'agent') return;
  const owners = "a setting changes only with the owner's OK";
  const key = String(p.key);
  if (key === 'sandbox_allow')
    throw refused({ gate: 'founder', reason: `${owners}; ask: hl propose sandbox <kind> [<value>] --why "..."${OR_COMMENT}` });
  const scope = (['agent', 'account', 'device', 'workspace'] as const).find((k) => p[k] != null);
  const name = scope === 'agent' ? String(p.agent).replace('.', '/') : String(p[scope ?? '']); // hl names an agent workspace/name
  const at = scope ? ` --${scope} ${name}` : '';
  const ask = p.reset === true ? `hl propose settings --reset ${key}` : `hl propose settings ${key}=<value>`;
  throw refused({ gate: 'founder', reason: `${owners}; ask: ${ask}${at} --why "..."${OR_COMMENT}` });
}

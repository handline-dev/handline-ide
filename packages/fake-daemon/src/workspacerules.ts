// The fake daemon's kept rules (docs/design/people-workspaces.md "Workspace rules"): workspace.rules, and put, which a test sets a rule by (no method of the contract sets one).
// A workspace's row beats the machine default's; a key set on neither is not listed.
import { SETTINGS, type Actor, type Workspace, type WorkspaceRule } from '@handline/contract';
import { Failure, invalidParams } from '#src/errors.ts';
import { identOf } from '#src/names.ts';

type Key = WorkspaceRule['key'];
interface Row {
  value: unknown;
  set_by: string;
  set_at: number;
}
interface Host {
  now: () => Date;
  spaces: { list(): Workspace[] };
  accounts: { list(): { accounts: { name: string }[] } };
  sessions: { keys(): Iterable<string> };
}
type Ok = (said: string, extra?: object) => object;

/** The permission modes, weakest first. */
const MODES: readonly string[] = SETTINGS.mode_max.choices;
const ARRANGERS: readonly string[] = SETTINGS.office_arrange.choices;
const names = (v: unknown) => Array.isArray(v) && v.every((x) => typeof x === 'string' && x !== '');
const whole = (v: unknown) => Number.isInteger(v) && (v as number) >= 0;
/** Each key's kind, and whether a value of it is a rule (not 0, empty or false). */
const KINDS: Record<Key, { valid: (v: unknown) => boolean; kind: string; on: (v: unknown) => boolean }> = {
  accounts: { valid: names, kind: 'a list of account names', on: (v) => (v as string[]).length > 0 },
  agent_cap: { valid: whole, kind: 'a whole number', on: (v) => v !== 0 },
  tools_deny: { valid: names, kind: 'a list of tool names', on: (v) => (v as string[]).length > 0 },
  mode_max: { valid: (v) => v === '' || MODES.includes(v as string), kind: `empty or ${MODES.join(', ')}`, on: (v) => v !== '' },
  review_required: { valid: (v) => typeof v === 'boolean', kind: 'true or false', on: (v) => v === true },
  summary_required: { valid: (v) => typeof v === 'boolean', kind: 'true or false', on: (v) => v === true },
  fold_required: { valid: (v) => typeof v === 'boolean', kind: 'true or false', on: (v) => v === true },
  land_by: { valid: (v) => typeof v === 'string', kind: "an agent's name or key (its key is kept)", on: (v) => v !== '' },
  screen_check_by: { valid: (v) => typeof v === 'string', kind: "an agent's name or key (its key is kept)", on: (v) => v !== '' },
  land_check: { valid: (v) => typeof v === 'string', kind: 'a shell command', on: (v) => v !== '' },
  handoff_check: { valid: (v) => typeof v === 'string', kind: 'a shell command', on: (v) => v !== '' },
  office_arrange: {
    valid: (v) => v === '' || ARRANGERS.includes(v as string),
    kind: `empty, ${ARRANGERS.join(' or ')}`,
    on: (v) => v !== '',
  },
  office_hang: { valid: (v) => typeof v === 'boolean', kind: 'true or false', on: (v) => v === true },
};
const isKey = (k: unknown): k is Key => typeof k === 'string' && Object.hasOwn(KINDS, k);
/** The most bytes a workspace's rules text should hold (team.RulesTextLimit). */
const TEXT_LIMIT = 2048;
/** The machine default's rows are kept under this key. */
const MACHINE = '';

export class FakeRules {
  private rows = new Map<string, Map<Key, Row>>();
  /** Each workspace's rules text size in bytes, by key; 0 when unset, as for a workspace with no rules. */
  readonly textBytes = new Map<string, number>();
  private host: Host;

  constructor(host: Host) {
    this.host = host;
  }

  owns = (method: string): boolean => method === 'workspace.rules';

  /** Sets or, with a null value, clears a rule as the owner, the way the live daemon's setting.set does for a rule key. */
  put(p: Record<string, unknown>): void {
    this.set({ ws: this.workspace(p.workspace), p, ok: () => ({}), actor: { kind: 'user', name: 'owner' } });
  }

  /** Takes a retired agent out of the rules that name it, as the live one does; a rule left naming none is cleared. */
  forget(agent: string): void {
    for (const rows of this.rows.values())
      for (const key of ['land_by', 'screen_check_by'] as const) {
        const row = rows.get(key);
        const named = String(row?.value ?? '').split(',');
        if (!row || !named.includes(agent)) continue;
        const left = named.filter((a) => a !== agent);
        if (left.length) rows.set(key, { ...row, value: left.join(',') });
        else rows.delete(key);
      }
  }

  rules(p: Record<string, unknown>): unknown {
    const ws = this.workspace(p.workspace);
    const rules = this.inForce(ws);
    return ws === MACHINE ? { rules } : { rules, text_bytes: this.textBytes.get(ws) ?? 0, limit_bytes: TEXT_LIMIT };
  }

  /** A workspace's key, by key or name; MACHINE when absent. */
  private workspace(ref: unknown): string {
    if (ref === undefined) return MACHINE;
    const ws = this.host.spaces.list().find((w) => w.key === ref || w.name === ref);
    if (!ws) throw new Failure('not_found', `no workspace ${String(ref)}`, { what: 'workspace' });
    return ws.key;
  }

  /** mode as an agent of workspace ws starts with it: held down to the mode_max in force there; as it is for an agent of none (""). */
  capMode(ws: string, mode: string): string {
    if (!ws) return mode;
    const max = this.inForce(ws).find((r) => r.key === 'mode_max' && r.on)?.value as string | undefined;
    return max && MODES.indexOf(mode) > MODES.indexOf(max) ? max : mode;
  }

  officeHang(ws: string): boolean {
    return this.inForce(ws).some((rule) => rule.key === 'office_hang' && rule.on);
  }

  allowedAccounts(ws: string): readonly string[] | undefined {
    return this.inForce(ws).find((rule) => rule.key === 'accounts' && rule.on)?.value as string[] | undefined;
  }

  private inForce(ws: string): WorkspaceRule[] {
    const own = this.rows.get(ws);
    const machine = this.rows.get(MACHINE);
    return (Object.keys(KINDS) as Key[]).flatMap((key) => {
      const row = own?.get(key) ?? machine?.get(key);
      if (!row) return [];
      const source = own?.has(key) && ws !== MACHINE ? 'workspace' : 'machine';
      return [{ key, value: row.value, on: KINDS[key].on(row.value), source, set_by: row.set_by, set_at: row.set_at }];
    });
  }

  private set({ ws, p, ok, actor }: { ws: string; p: Record<string, unknown>; ok: Ok; actor: Actor }) {
    if (!isKey(p.key)) throw invalidParams(`key is one of ${Object.keys(KINDS).join(', ')}`, 'key');
    const key = p.key;
    if (p.value === null) {
      this.rows.get(ws)?.delete(key);
      return ok(`${key} is cleared.`);
    }
    if (!KINDS[key].valid(p.value)) throw invalidParams(`${key} is ${KINDS[key].kind}`, 'value');
    if (key === 'accounts') {
      const known = new Set(this.host.accounts.list().accounts.map((a) => a.name));
      const missing = (p.value as string[]).filter((a) => !known.has(a));
      if (missing.length) throw invalidParams(`no account ${missing.join(', ')}`, 'value');
    }
    const value = (key === 'land_by' || key === 'screen_check_by') && p.value !== '' ? this.agentKey(ws, p.value as string) : p.value;
    const rows = this.rows.get(ws) ?? new Map<Key, Row>();
    this.rows.set(ws, rows);
    rows.set(key, { value, set_by: actor.name, set_at: Math.floor(this.host.now().getTime() / 1000) });
    return ok(`${key} is set.`);
  }

  /** The key who names, as addr.Resolve finds it: a key, an agent of workspace ws, an agent whose name no other has; else refused. */
  private agentKey(ws: string, who: string): string {
    const agents = [...this.host.sessions.keys()].map((k) => identOf(k));
    const named = agents.filter((a) => a.name === who);
    const hit = agents.find((a) => a.key === who) ?? named.find((a) => a.workspace === ws) ?? (named.length === 1 ? named[0] : undefined);
    if (!hit) throw invalidParams(`no agent ${who}`, 'value');
    return hit.key;
  }
}

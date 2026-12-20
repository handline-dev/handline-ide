// A person's account_split (how the agents on their accounts are placed), as the live daemon keeps it on their people row: set by that
// person alone, manual while they have none, and asked once they have two accounts (Account.placement_ask).
import { SETTINGS, type Methods, type SettingValue, type Timestamp } from '@handline/contract';
import { badRequest, refused } from '#src/errors.ts';
import { OWNER } from '#src/names.ts';

type Item = Methods['settings.list']['result']['settings'][number];

type Split = SettingValue<'account_split'>;
const SPLITS: readonly string[] = SETTINGS.account_split.choices;

export class FakePlacement {
  /** Each person's own value; the owner's is auto, as on an install whose people ran before the setting was theirs. */
  private kept = new Map<string, { value: Split; by: string; at: number }>([[OWNER, { value: 'auto', by: OWNER, at: 0 }]]);
  private now: () => Timestamp;

  constructor(now: () => Timestamp) {
    this.now = now;
  }

  /** Whether person, who has `accounts` accounts, is to be asked: two or more, and no value of their own. */
  ask = (person: string, accounts: number): boolean => accounts >= 2 && !this.kept.has(person);

  /** settings.list's account_split row for person: their own value, else manual. */
  row(person: string): Item {
    const d = SETTINGS.account_split;
    const own = this.kept.get(person);
    return {
      key: 'account_split',
      label: d.label,
      group: d.group,
      kind: d.kind,
      scopes: [...d.scopes],
      choices: [...d.choices],
      value: own?.value ?? d.default,
      default: d.default,
      differs: own !== undefined,
      changed_by: own?.by ?? null,
      changed_at: own?.at ?? null,
      effect: d.effect,
    };
  }

  /** setting.set of person's account_split by caller ('' for an agent), null a reset; refused (gate person) for anyone else's. */
  set(person: string, value: unknown, caller: string): string {
    if (caller !== person) throw refused({ gate: 'person', reason: 'account_split is set only by the person whose accounts it places' });
    if (value !== null && !SPLITS.includes(value as string)) throw badRequest(`account_split is one of ${SPLITS.join(', ')}`, 'value');
    if (value === null) {
      this.kept.delete(person);
      return 'account_split taken away: agents stay on their accounts';
    }
    this.kept.set(person, { value: value as Split, by: person, at: Math.floor(Date.parse(this.now()) / 1000) });
    return value === 'auto' ? 'agents are placed on the account with room' : 'agents stay on their accounts';
  }
}

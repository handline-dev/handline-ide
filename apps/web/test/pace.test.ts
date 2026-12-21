import { describe, expect, it } from 'vitest';
import { accountAhead, paceWords, toolPace, worstPace } from '#src/usage/pace.ts';

const now = Date.parse('2026-10-26T12:00:00Z');
const DAY = 86400_000;
// Half the week gone: the reset is 3.5 days away.
const acct = (name: string, used: number, login_state = 'ok') => ({
  name,
  login_state,
  weekly: { used_pct: used, resets_at: new Date(now + 3.5 * DAY).toISOString() },
});
const pace = (as: ReturnType<typeof acct>[], usd: [string, number][] = []) =>
  paceWords(as as Parameters<typeof paceWords>[0], new Map(usd), now)?.text ?? null;

describe('paceWords', () => {
  it('is used minus the share of the week gone, weighed by weekly budget', () => {
    expect(
      pace(
        [acct('a', 30), acct('b', 70)],
        [
          ['a', 30],
          ['b', 10],
        ],
      ),
    ).toBe('10% behind pace'); // (-20*30 + 20*10) / 40
  });
  it('weighs equally when no account has a budget', () => {
    expect(pace([acct('a', 40), acct('b', 70)])).toBe('On pace');
  });
  it('leaves out a logged-out account and one with no current reading', () => {
    const none = { name: 'c', login_state: 'ok', weekly: null };
    const ended = { name: 'd', login_state: 'ok', weekly: { used_pct: 0, resets_at: new Date(now - DAY).toISOString() } };
    expect(pace([acct('a', 30), acct('b', 100, 'needs_login'), none as never, ended as never])).toBe('20% behind pace');
    expect(pace([acct('b', 100, 'needs_login')])).toBe(null);
  });
});

describe('paceWords bounds', () => {
  it('reads behind or ahead past 5 points either way, else On pace', () => {
    expect(pace([acct('a', 45)])).toBe('On pace');
    expect(pace([acct('a', 55)])).toBe('On pace');
    expect(pace([acct('a', 42)])).toBe('8% behind pace');
    expect(pace([acct('a', 60)])).toBe('10% ahead');
  });
  it('reads one account ahead of its line past 5 points only', () => {
    expect(accountAhead({ used_pct: 62, line_pct: 50 })).toBe('12% ahead');
    expect(accountAhead({ used_pct: 55, line_pct: 50 })).toBe(null);
    expect(accountAhead(null)).toBe(null);
  });
});

describe('toolPace and worstPace', () => {
  const words = (used: number) => paceWords([acct('a', used)] as Parameters<typeof paceWords>[0], new Map(), now);
  const pick = (claude: ReturnType<typeof toolPace>, codex: ReturnType<typeof toolPace>) =>
    worstPace([
      { name: 'Claude', pace: claude },
      { name: 'Codex', pace: codex },
    ])?.text ?? null;
  const even = toolPace({ words: words(50), short: false, loses: false });
  const behind = toolPace({ words: words(30), short: false, loses: true });
  const ahead = toolPace({ words: words(60), short: false, loses: false });
  const short = toolPace({ words: words(50), short: true, loses: false });
  it('says behind pace only beside a loss, and Runs short under the ahead band', () => {
    expect(toolPace({ words: words(30), short: false, loses: false })?.text).toBe('On pace');
    expect(behind?.text).toBe('20% behind pace');
    expect(short).toMatchObject({ text: 'Runs short', ahead: true });
    expect(toolPace({ words: words(60), short: true, loses: false })?.text).toBe('10% ahead');
  });
  it('names the tool in the worse state: short, then ahead, then behind', () => {
    expect(pick(ahead, short)).toBe('Codex · Runs short');
    expect(pick(ahead, behind)).toBe('Claude · 10% ahead');
    expect(pick(even, behind)).toBe('Codex · 20% behind pace');
    expect(pick(even, null)).toBe('Claude · On pace');
  });
  it('names none when both are on pace, or there is one tool', () => {
    expect(pick(even, even)).toBe('On pace');
    expect(worstPace([{ name: 'Claude', pace: short }])?.text).toBe('Runs short');
    expect(pick(null, null)).toBe(null);
  });
});

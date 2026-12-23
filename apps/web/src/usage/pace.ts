// What a tool's week says, in one head: on pace, when it runs out, how much is used, or full. Pure: the caller passes the times.

/** From this share of the week used, the head says the percent: the amount left is then what a person needs, not the trend. */
const USED_FROM = 80;

export type Pace = {
  /** The Usage head: its word, then the line under or beside it. */
  head: string;
  detail: string;
  /** The status bar's phrase, after the tool's name. */
  text: string;
  /** Amber or red: the head is a warning. */
  ahead: boolean;
  tone: 'ok' | 'warn' | 'danger';
  /** Orders two of them: the higher one is the one to show where there is room for one. */
  worse: number;
};

/** `used` is the share of the tool's week used (0-100), `out` when it runs out before it resets (null when it lasts), `reset` when its week
 *  resets, `day` words a time. Null with no reading. */
export function weekState({
  used,
  out,
  reset,
  day,
}: {
  used: number | null;
  out: string | null;
  reset: string | null;
  day: (iso: string) => string;
}): Pace | null {
  if (used === null) return null;
  const outAt = out && day(out);
  const resetAt = reset && day(reset);
  const wait = resetAt ? `then wait for reset ${resetAt}` : '';
  if (used >= 100) {
    return {
      head: 'Full',
      detail: resetAt ? `back ${resetAt}` : '',
      text: resetAt ? `full till ${resetAt}` : 'full',
      ahead: true,
      tone: 'danger',
      worse: 300,
    };
  }
  if (used >= USED_FROM) {
    const pct = `${Math.round(used)}%`;
    const detail = outAt ? [`runs out ${outAt}`, wait].filter(Boolean).join(' · ') : resetAt ? `lasts to reset ${resetAt}` : '';
    return { head: `${pct} used`, detail, text: pct, ahead: true, tone: 'warn', worse: 200 + used };
  }
  if (outAt) return { head: `Runs out ${outAt}`, detail: wait, text: `runs out ${outAt}`, ahead: true, tone: 'warn', worse: 100 };
  return { head: 'On pace', detail: resetAt ? `lasts to reset ${resetAt}` : '', text: 'on pace', ahead: false, tone: 'ok', worse: 0 };
}

/** The word of the tool in the worse state, its name in front. */
export function worstPace(tools: readonly { name: string; pace: Pace | null }[]): Pace | null {
  const read = tools.flatMap((t) => (t.pace ? [{ name: t.name, pace: t.pace }] : []));
  if (!read.length) return null;
  const worst = read.reduce((a, b) => (b.pace.worse > a.pace.worse ? b : a));
  return { ...worst.pace, text: `${worst.name} ${worst.pace.text}` };
}

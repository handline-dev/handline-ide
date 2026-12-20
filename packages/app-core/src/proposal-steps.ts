import { changeRows } from '#src/proposal-words.ts';

// A proposal's steps as the rows a card draws: steps of one kind that are only a name fold into one row of names; a step with
// detail, or one that needs the founder's word, keeps its own row. Pure.

export type StepIn = {
  kind: string;
  agent: string;
  diff: string;
  file?: string;
  before?: string;
  after?: string;
  preflight?: string;
  worktree?: readonly string[];
  /** An add's job in one line, from the lead. */
  job?: string;
};

/** `at`: the steps' places in the proposal, for a refusal that names one. */
export type StepRow = { kind: string; at: number[] } & ({ names: string[] } | { step: StepIn });

const onlyName = (s: StepIn) => {
  const asks = Boolean(s.preflight || s.worktree?.length || s.job);
  // A line other than the daemon's own "<kind> agent <name>" says something the name alone does not.
  const said = s.diff.split('\n').some((l) => l.trim() && l.trim() !== `${s.kind} agent ${s.agent}` && l.trim() !== s.agent);
  const detail = s.kind === 'run' || s.after != null || said || changeRows(s.diff, s.kind).some((r) => !('text' in r));
  return !asks && !detail;
};

export function stepRows(steps: readonly StepIn[], nameOf: (key: string) => string): StepRow[] {
  const out: StepRow[] = [];
  const folded = new Map<string, { kind: string; at: number[]; names: string[] }>();
  steps.forEach((s, i) => {
    if (!onlyName(s)) return void out.push({ kind: s.kind, at: [i], step: s });
    const row = folded.get(s.kind);
    if (row) {
      row.names.push(nameOf(s.agent));
      row.at.push(i);
      return;
    }
    const fresh = { kind: s.kind, at: [i], names: [nameOf(s.agent)] };
    folded.set(s.kind, fresh);
    out.push(fresh);
  });
  return out;
}

/** Which step a refused apply names, and its sentence: a bundle's "step 4 of 7 (retire kit) failed: <why> Nothing was changed..."
 *  is step 3 (from 0); a single change's error is its only step's. */
export function refusedStep(error: string | null | undefined, steps: number): { at: number; why: string } | null {
  if (!error) return null;
  const m = /^step (?<n>\d+) of \d+ \([^)]*\) failed: (?<why>.*?)(?:\s*Nothing was changed:.*)?$/s.exec(error)?.groups;
  if (m) return { at: Number(m.n) - 1, why: (m.why ?? '').trim() };
  return steps === 1 ? { at: 0, why: error } : null;
}

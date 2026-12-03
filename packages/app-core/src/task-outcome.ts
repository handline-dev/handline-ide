// What a done task's evidence says about a check: PASS or FAIL, the PR, the head. tools/merge_ready.py reads the same format
// (AUDIT_PASS and UX_PASS), so a change to one changes both.
export interface TaskOutcome {
  verdict: 'PASS' | 'FAIL' | null;
  pr: number | null;
  sha: string | null;
  /** A live check of the running app (the ux check), not a code audit. */
  live: boolean;
  /** The evidence after the verdict and the head: what the checker said. */
  rest: string;
}

const SHA = '@(?<sha>[0-9a-f]{7,40})\\b';
const prNumber = (s: string | null | undefined) => {
  const m = /(?:PR\s*#?|#)(?<n>\d+)/i.exec(s ?? '')?.groups?.n;
  return m ? Number(m) : null;
};

/** The verdict word first and the head right after, or PR and head first and the verdict after; anything else standing before it is no verdict. */
function verdictOf(e: string): { verdict: 'PASS' | 'FAIL'; rest: string } | null {
  for (const v of ['PASS', 'FAIL'] as const) {
    const first = new RegExp(`^(?:(?:UX live|Web half) )?${v}\\b[:,]?\\s*(?:on\\s+)?(?:PR\\s*)?(?:#(\\d+)\\s*)?${SHA}[:,]?\\s*`).exec(e);
    const last = new RegExp(`^(?:PR\\s*#?(\\d+)\\s+)?${SHA}\\s+${v}\\b[:,]?\\s*`).exec(e);
    const hit = first ?? last;
    // The PR the check was of is said on the line above, not again in what was said.
    if (hit) return { verdict: v, rest: e.slice(hit[0].length).replace(/^PR\s*#?\d+\b[:,]?\s*/i, '') };
  }
  return null;
}

export function taskOutcome(evidence: string | null | undefined, title: string | null | undefined): TaskOutcome {
  const e = (evidence ?? '').trim();
  const t = title ?? '';
  const v = verdictOf(e);
  return {
    verdict: v?.verdict ?? null,
    rest: v ? v.rest : e,
    pr: prNumber(e) ?? prNumber(t),
    // "@<sha>" in a verdict line, or a done whose whole evidence is the commit (the land_by agent's done).
    sha: new RegExp(SHA).exec(e)?.groups?.sha ?? /^(?<sha>(?=[0-9]*[a-f])[0-9a-f]{7,40})$/.exec(e)?.groups?.sha ?? null,
    live: /^(?:UX live|Web half)\b/.test(e) || /^(?:live[- ]check|re-?check)\b/i.test(t),
  };
}

// An agent's sandbox_allow text: one entry per line, `<day> <kind> <value>`, as the daemon keeps it. Pure.

type Kind = 'host' | 'command' | 'write' | 'cert';
type Allowance = { line: string; day: string; kind: Kind; value: string; rest: string };

/** The list's entries in order; a line that does not read as one is left out, as the daemon leaves it out. Each carries `rest`: the list with
 * that entry taken out, one entry per line, which is what removing it writes. */
export function allowancesOf(text: string): Allowance[] {
  const found = text.split('\n').flatMap((l) => {
    const m = /^(?<day>\d{4}-\d{2}-\d{2}) (?<kind>host|command|write|cert)(?: (?<value>.+))?$/.exec(l.trim())?.groups;
    return m ? [{ line: l.trim(), day: m.day, kind: m.kind as Kind, value: m.value ?? '' }] : [];
  });
  return found.map((a) => ({
    ...a,
    rest: found
      .filter((o) => o.line !== a.line)
      .map((o) => o.line)
      .join('\n'),
  }));
}

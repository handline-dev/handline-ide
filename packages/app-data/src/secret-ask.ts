// What Save sends for a secret ask: only a typed value whose field is still open. A name kept since it was typed, and not being replaced,
// hides its field, so its old typed value is not sent over the one kept; a name that changes mode or is deleted has no field. Pure.

type Name = { name: string; op: string; kept_at?: string | null };

/** Whether a name shows its field: one to add, not kept yet or being replaced. */
export const secretOpen = (n: Name, replacing: ReadonlySet<string>) => n.op === 'add' && (!n.kept_at || replacing.has(n.name));

/** The values to save: the non-empty typed values of the names whose field is open. */
export function secretValuesToSave(
  names: readonly Name[],
  values: Readonly<Record<string, string>>,
  replacing: ReadonlySet<string>,
): Record<string, string> {
  const send = names.filter((n) => secretOpen(n, replacing) && values[n.name]);
  return Object.fromEntries(send.map((n) => [n.name, values[n.name]]));
}

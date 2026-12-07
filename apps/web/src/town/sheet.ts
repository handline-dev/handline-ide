// The town's people sheet and which person each agent is, apart from the 3D room, so any screen can draw an agent's face cheaply.
export const PEOPLE_SHEET = `${import.meta.env.BASE_URL}town/people.png`;
/** A person's speech bubble, and the same bubble in blue with three dots: one with messages to the founder unread. */
export const BUBBLE = `${import.meta.env.BASE_URL}town/bubble.png`;
export const MAIL_BUBBLE = `${import.meta.env.BASE_URL}town/mail.png`;
/** The sheet's cells: a row per person, a column per pose. */
export const SHEET = { cell: [144, 240], size: [576, 6000], walk: 183 } as const;
/** How many people the sheet holds: first each person in their own clothes, then heads in another's clothes. */
export const PEOPLE = SHEET.size[1] / SHEET.cell[1];
export const OWN_CLOTHES = 13;

export const hashOf = (key: string) => [...key].reduce((n, ch) => (n * 31 + ch.charCodeAt(0)) >>> 0, 7);

/** A sheet row per person from its key, so it keeps it: the first from there on that no teammate has yet, someone in their own clothes
 *  while any is left. The team chooses in the order of its names, whatever order it comes in (an office puts its lead first), so every
 *  screen gives an agent the same face; `temps`, after it, never take a teammate's. */
export function figuresOf(people: readonly { key: string; name?: string }[], temps: readonly { key: string }[] = []): Map<string, number> {
  const taken = new Set<number>();
  const round = (from: number, n: number, h: number) => Array.from({ length: n }, (_, i) => from + ((h + i) % n));
  const byName = (p: { key: string; name?: string }) => p.name ?? p.key;
  const ordered = [...[...people].sort((a, b) => byName(a).localeCompare(byName(b)) || a.key.localeCompare(b.key)), ...temps];
  return new Map(
    ordered.map((p) => {
      const h = hashOf(p.key);
      const order = [...round(0, OWN_CLOTHES, h), ...round(OWN_CLOTHES, PEOPLE - OWN_CLOTHES, h)];
      const figure = order.find((f) => !taken.has(f)) ?? order[0];
      taken.add(figure);
      return [p.key, figure];
    }),
  );
}

/** Each agent's row as Town gives it: teammates in one workspace take different people, in the order agents.list has them. */
export function figureRows(agents: readonly { key: string; name?: string; workspace?: string | null }[]): Map<string, number> {
  const by = new Map<string, { key: string; name?: string }[]>();
  for (const a of agents) {
    const w = a.workspace ?? '';
    by.set(w, [...(by.get(w) ?? []), a]);
  }
  return new Map([...by.values()].flatMap((g) => [...figuresOf(g)]));
}

// Which person each agent is, apart from the 3D room, so any screen can draw an agent's face cheaply.
import { PEOPLE as DRESSED } from '#src/town/figures.gen.ts';

/** A person's speech bubble, and the same bubble in blue with three dots: one with messages to the founder unread. */
export const BUBBLE = `${import.meta.env.BASE_URL}town/bubble.png`;
export const MAIL_BUBBLE = `${import.meta.env.BASE_URL}town/mail.png`;
/** How tall a walking person stands on the founder's sheets (look.ts), in sheet pixels: a sheet without its own `tall` is drawn to it. */
export const SHEET = { walk: 183 } as const;
/** How many people there are (dress.ts). */
export const PEOPLE = DRESSED.length;

export const hashOf = (key: string) => [...key].reduce((n, ch) => (n * 31 + ch.charCodeAt(0)) >>> 0, 7);

/** A sheet row per person from its key, so it keeps it: the first from there on that no teammate has yet. The team chooses in the order
 *  of its names, whatever order it comes in (an office puts its lead first), so every screen gives an agent the same face. */
export function figuresOf(people: readonly { key: string; name?: string }[]): Map<string, number> {
  const taken = new Set<number>();
  const round = (from: number, n: number, h: number) => Array.from({ length: n }, (_, i) => from + ((h + i) % n));
  const byName = (p: { key: string; name?: string }) => p.name ?? p.key;
  const ordered = [...people].sort((a, b) => byName(a).localeCompare(byName(b)) || a.key.localeCompare(b.key));
  return new Map(
    ordered.map((p) => {
      const h = hashOf(p.key);
      const order = round(0, PEOPLE, h);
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

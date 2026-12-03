// A letter shortcut read by the key pressed, not the letter typed: with a Korean (or any non-Latin) input on, M types 'ㅡ' but its
// code is still KeyM. A key with no letter code falls back to what it typed.
export const letterOf = (e: { code?: string; key: string }): string =>
  /^Key[A-Z]$/.test(e.code ?? '') ? e.code!.slice(3).toLowerCase() : e.key.toLowerCase();

type Mods = { metaKey: boolean; ctrlKey: boolean; altKey: boolean; shiftKey: boolean };
/** Cmd, Ctrl or Option is held (Shift alone is typing, not a chord). */
export const chorded = (e: Omit<Mods, 'shiftKey'>): boolean => e.metaKey || e.ctrlKey || e.altKey;
/** Exactly the modifiers named are held, and no other. */
export const onlyMods = (e: Mods, held: Partial<Record<'meta' | 'ctrl' | 'alt' | 'shift', true>>): boolean =>
  e.metaKey === !!held.meta && e.ctrlKey === !!held.ctrl && e.altKey === !!held.alt && e.shiftKey === !!held.shift;

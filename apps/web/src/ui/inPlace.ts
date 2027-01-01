/** Failures a dialog or pane draws in its own card: the store's toast for the same one is not raised. */
const said = new WeakSet<object>();
export const saidInPlace = (e: unknown): void => void (typeof e === 'object' && e !== null && said.add(e));
export const wasSaidInPlace = (e: unknown): boolean => typeof e === 'object' && e !== null && said.has(e);

/** `part` as a whole percent of `whole`, 0 when there is no whole. */
export const pct = (part: number, whole: number) => (whole > 0 ? Math.round((part / whole) * 100) : 0);

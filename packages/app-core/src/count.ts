/** A number with its word, plural unless it is one: 1 file, 3 files. */
export const count = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`;

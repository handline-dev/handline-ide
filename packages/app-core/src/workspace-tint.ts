/** The colour (0 to 5) a workspace with none kept is drawn in: it follows the key's number, so a rename keeps it and workspaces made one
 * after another differ. */
export const tintOf = (key: string): number => {
  const n = Number(/\d+$/.exec(key)?.[0] ?? [...key].reduce((h, c) => (h * 31 + c.charCodeAt(0)) >>> 0, 7));
  return n % 6;
};

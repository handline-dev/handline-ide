/** What a page in a web tab may load: an http(s) address. */
export const showable = (src: string): boolean => {
  try {
    return /^https?:$/.test(new URL(src).protocol);
  } catch {
    return false;
  }
};

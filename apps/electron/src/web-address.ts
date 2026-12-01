/** What a page in a web tab may load or open: an http(s) address. */
export const showable = (src: string): boolean => {
  try {
    return /^https?:$/.test(new URL(src).protocol);
  } catch {
    return false;
  }
};

/** What a web tab's webview may start on: also the blank page an agent's tab starts on before it navigates. Its popups and
 * navigations stay to showable. */
export const attachable = (src: string): boolean => src === 'about:blank' || showable(src);

// The app's theme follows the system's: `.dark` on <html> switches every colour token in styles.css.
const dark = matchMedia('(prefers-color-scheme: dark)');
const apply = () => document.documentElement.classList.toggle('dark', dark.matches);
apply();
dark.addEventListener('change', apply);
/** Whether the app draws in its dark theme now. */
export const isDark = (): boolean => dark.matches;
/** `f` called each time the app's theme changes, after its colours did. */
export const onThemeChange = (f: () => void): void => dark.addEventListener('change', f);
// Another app in front: the whole window draws in the unfocused colours (styles.css .unfocused). The shell's word on it counts over the
// document's, which says it has the focus when a window that had it reloads behind another app, and after a press given by DevTools to a
// window behind.
let told: boolean | null = null;
const away = () => document.documentElement.classList.toggle('unfocused', !(told ?? document.hasFocus()));
export function windowFocus({ focused }: { focused: boolean }): void {
  told = focused;
  away();
}
away();
addEventListener('focus', away);
addEventListener('blur', away);

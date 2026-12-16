// The app's theme follows the system's: `.dark` on <html> switches every colour token in styles.css.
const dark = matchMedia('(prefers-color-scheme: dark)');
const apply = () => document.documentElement.classList.toggle('dark', dark.matches);
apply();
dark.addEventListener('change', apply);
// Another app in front: the whole window draws in the unfocused colours (styles.css .unfocused). The shell's word on it counts over the
// document's, which has no focus either while a web tab's page has it.
let told: boolean | null = null;
const away = () => document.documentElement.classList.toggle('unfocused', !(told ?? document.hasFocus()));
export function windowFocus({ focused }: { focused: boolean }): void {
  told = focused;
  away();
}
away();
addEventListener('focus', away);
addEventListener('blur', away);

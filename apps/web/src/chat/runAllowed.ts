// The run a person just allowed on this screen: its terminal takes the keys as it goes live, so a prompt (a password) is answered at
// once. The next focus anywhere ends it: the terminal taking the keys, or the person putting the cursor somewhere else meanwhile.

let allowed: number | null = null;
const forget = () => (allowed = null);

/** Allow pressed on a command: kept until the focus next moves, or the Allow is refused. */
export function markAllowed(proposal: number): void {
  allowed = proposal;
  document.removeEventListener('focusin', forget);
  document.addEventListener('focusin', forget, { once: true });
}

/** An Allow that did not go through. */
export function forgetAllowed(proposal: number): void {
  if (allowed === proposal) forget();
}

/** Whether the run's terminal takes the keys as it goes live. */
export const takesKeys = (proposal: number): boolean => allowed === proposal;

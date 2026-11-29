// What the page shows before it connects: the app, a wait for the desktop app's token, why the desktop app could not pair, or (only in a
// browser) the pairing form. Inside the desktop app the pairing form is never drawn.

export type TokenView = 'connect' | 'wait' | 'failed' | 'pair';

export function tokenView(a: { needsToken: boolean; token: string | null; inShell: boolean; shellSaidNone: boolean }): TokenView {
  if (!a.needsToken || a.token) return 'connect';
  if (!a.inShell) return 'pair';
  return a.shellSaidNone ? 'failed' : 'wait';
}

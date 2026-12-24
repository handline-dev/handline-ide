// Only fixed copy crosses into a cluster failure reply. Child and RPC errors
// can include local paths, commands or values from a user or server.
export const clusterMessages = {
  join: 'Could not join the cluster',
  signIn: 'Could not sign in',
  leave: 'Could not leave the cluster',
  decline: 'Could not decline the invite',
  promote: 'Could not transfer the board',
  logout: 'Could not log out',
  joinTimeout: 'The main computer did not answer in time.', // copy-ok: short sentence requested for the Join toast
  signInTimeout: 'Sign-in timed out',
  leaveTimeout: 'Leaving the cluster timed out',
  unreachable: 'Main computer unavailable',
  invalidInvite: 'Invite no longer valid',
  alreadyJoined: 'Already in this cluster',
  notALink: 'Not a connect link',
};

const reasons: Partial<Record<string, string>> = {
  'A browser sign-in is already waiting': 'Sign-in already in progress',
  'Name needed': 'Name needed',
  'Not signed in': 'Not signed in',
  'Sign-in timed out': clusterMessages.signInTimeout,
  'This Mac is already in that cluster': clusterMessages.alreadyJoined,
  "This Mac is being made that cluster's main computer": 'Transfer in progress',
  "This Mac is that cluster's main computer already": 'Already the main computer',
  "This Mac is that cluster's main computer: make another of its devices main first": 'Make another device main first',
  'This device has no invite to this cluster: open the invite link again': 'Open the invite link again',
  'This account already has a device here. Approve this one from it, or add it with a pairing code from it.': 'Approve from another device',
  'not an invite link': 'Invalid invite link',
  'the account server did not answer: try again': 'Account server unavailable',
  'the main computer cannot reach the account server': 'Account server unavailable',
  'the main computer does not answer': clusterMessages.unreachable,
  'the sign-in expired: open the invite link again': 'Sign-in expired',
  'this device needs approval': 'Device approval needed',
  'this machine keeps no copy of the board': 'No board on this device',
  'this Mac has not joined that cluster': 'Cluster missing on this Mac',
  'This link is no longer valid: make a new one on the other Mac (Connect a device)': 'Connect link expired or used',
  'give the connect link, or the address and the code': 'Connect link or code needed',
};
const safeMessages = new Set([...Object.values(clusterMessages), ...Object.values(reasons)]);

export function clusterFailure(error: unknown, fallback: string): string {
  const message = error instanceof Error ? error.message : typeof error === 'string' ? error : '';
  const lines = message.trim().split(/\r?\n/);
  const line =
    lines
      .at(-1)
      ?.trim()
      .replace(/^(?:join|sign-in|leave) refused: /, '') ?? '';
  if (safeMessages.has(line)) return line;
  if (Object.hasOwn(reasons, line)) return reasons[line] ?? fallback;
  if (line.startsWith('This Mac is already in ')) return clusterMessages.alreadyJoined;
  if (/^account server: invalid_invite \(\d{3}\)$/.test(line)) return clusterMessages.invalidInvite;
  if (/^not a (?:pairing|invite) link|^(?:the|this) pairing link /.test(line)) return clusterMessages.notALink;
  if (
    lines.includes('join refused: the main computer does not answer') ||
    /^(?:cannot reach the main computer|the cluster has no owner machine on the relay:)/.test(line)
  )
    return clusterMessages.unreachable;
  return fallback;
}

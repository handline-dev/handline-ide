// What an invite link says of itself, and what a failed invite call says, mapped from the words Go answers with.
import { Alert } from 'react-native';
import { saidBy } from '#src/clusters.ts';
import { INVITE_GONE, inCluster, offlineUntil } from '#src/join/words.ts';

export interface InviteFacts {
  cluster: string;
  from: string;
  role: 'Owner' | 'Member' | null;
}

/** From the link's fragment, for display only: the ticket decides the cluster. */
export function inviteFacts(link: string): InviteFacts {
  const q = new URLSearchParams(link.split('#')[1] ?? '');
  const role = q.get('role');
  return {
    cluster: q.get('cluster') || 'the cluster',
    from: q.get('from') || 'the owner',
    role: role === 'owner' ? 'Owner' : role === 'member' ? 'Member' : null,
  };
}

const CLOSED = 'the sign-in was closed';
const OFFLINE = /no owner \w+ on the relay/; // Go's words for an owner's Mac that is not on the relay

/** Says why an invite call failed; `close` runs once an invite that cannot be joined is told, and `again` is offered when the owner's
 * Mac is offline. Closing the sign-in sheet says nothing. */
export function sayInviteFailed(e: unknown, facts: InviteFacts, then: { close: () => void; again?: () => void }): void {
  const { close, again } = then;
  const ok = [{ text: 'OK', onPress: close }];
  const said = saidBy(e);
  if (said.includes(CLOSED)) return;
  if (said.includes('invalid_invite')) return Alert.alert('This invite no longer works', INVITE_GONE(facts.from), ok);
  if (said.includes('already_member')) return Alert.alert(`Already in ${facts.cluster}`, inCluster(facts.cluster), ok);
  if (OFFLINE.test(said) && again)
    return Alert.alert(`${facts.from}'s Mac is offline`, offlineUntil(facts.cluster), [
      { text: 'Cancel', style: 'cancel' },
      { text: 'Try again', isPreferred: true, onPress: again },
    ]);
  Alert.alert("Couldn't join", said);
}

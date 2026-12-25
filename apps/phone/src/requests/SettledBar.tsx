// A press whose end already held elsewhere, said as the result it is in the place of the buttons: the daemon's own sentence.
import { Check, Minus, X } from 'lucide-react-native';
import type { Settled } from '@handline/app-data';
import { EndedBar } from '#src/requests/EndedBar.tsx';

const WENT = ['approved', 'answered', 'allowed'];
const GONE = ['removed', 'ended', 'withdrawn', 'expired'];

export function SettledBar({ settled }: { settled: Settled }) {
  const icon = settled.same || WENT.includes(settled.outcome) ? Check : GONE.includes(settled.outcome) ? Minus : X;
  return <EndedBar icon={icon} said={settled.reason} ok={settled.same} />;
}

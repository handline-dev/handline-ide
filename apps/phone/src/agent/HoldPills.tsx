// What holds an agent's work, by its mark, and the buttons that get past it: the same in its chat's bar and on its task's page.
import { useNavigation } from '@react-navigation/native';
import { ArrowLeftRight, CloudOff, Gauge, Hourglass, Play } from 'lucide-react-native';
import { useWrite } from '@handline/app-data';
import { Pill } from '#src/ui/Pill.tsx';

export const HOLD_MARK = { busy: Hourglass, offline: CloudOff, limit: Gauge } as const;

export function ChangeAccountPill({ agent }: { agent: string }) {
  const nav = useNavigation();
  return <Pill primary icon={ArrowLeftRight} label="Change account" onPress={() => nav.navigate('AgentAccount', { agent })} />;
}

/** The person's accounts are on their own page in Settings, opened with Settings to go back to. */
export function AccountsPill({ label = 'Accounts' }: { label?: string }) {
  const nav = useNavigation();
  return <Pill primary label={label} onPress={() => nav.navigate('Settings', { screen: 'You', initial: false })} />;
}

/** Starts the agent where it is, past its device's limit. */
export function ForceStartPill({ agent }: { agent: string }) {
  const start = useWrite('agent.force_start', agent);
  return <Pill primary icon={Play} label="Start now" busy={start.isPending} onPress={() => start.mutate({ agent })} />;
}

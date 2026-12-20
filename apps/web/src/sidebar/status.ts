// The sidebar's status row: the machine's level and line, keep-awake, the inbox count and the week's Usage %.
import { useRead } from '@handline/app-data';
import { useMachine } from '#src/settings/data/machine.ts';

export type Level = 'ok' | 'held' | 'down';
const LEVELS: readonly Level[] = ['ok', 'held', 'down'];
const levelOf = (v: string | undefined): Level => LEVELS.find((l) => l === v) ?? 'ok';

export function useStatusRow() {
  const status = useRead('daemon.status', {});
  // The machine's own name: its name.local without .local (terminal_host is the terminal kind, not the machine).
  const mdns = useRead('connection.addresses', {}).data?.addresses.find((a) => a.kind === 'mdns')?.host;
  const machine = useMachine();
  const s = status.data;
  const paused = s?.paused ?? null;
  // Agents waiting for an account are said by Usage, which opens where it is fixed; the dot and its line keep the other holds.
  const account = !status.isError && s?.health?.kind === 'account' ? s.health : null;
  return {
    level: status.isError ? 'down' : account ? 'ok' : levelOf(s?.health?.level),
    text: status.isError ? "Can't reach Handline" : account ? '' : (s?.health?.text ?? ''),
    /** Agents held back waiting for an account: how many, and the daemon's line naming why. */
    accountWait: account ? { count: account.count ?? 1, text: account.text } : null,
    /** What holds (DaemonHealth.kind) and, for a CPU limit, that machine's node id. */
    kind: status.isError ? undefined : s?.health?.kind,
    machine: s?.health?.machine,
    host: mdns?.replace(/\.local$/, '') ?? '',
    /** The accounts' week left as the Usage page's header reads it (DaemonStatus.week_left_pct). */
    weekLeft: s?.week_left_pct ?? null,
    /** The accounts together run out within the week ahead (DaemonStatus.week_short). */
    weekShort: s?.week_short ?? false,
    awake: machine.awake,
    awakeChoices: machine.awakeChoices,
    /** Whether the daemon holds the machine awake now (DaemonStatus.keep_awake.held); null from a daemon that does not say. */
    held: s?.keep_awake ? s.keep_awake.held : null,
    setAwake: machine.setAwake,
    paused,
    pending: machine.pending,
  };
}

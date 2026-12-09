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
  return {
    level: status.isError ? 'down' : levelOf(s?.health?.level),
    text: status.isError ? "Can't reach Handline" : (s?.health?.text ?? ''),
    /** What holds (DaemonHealth.kind) and, for a CPU limit, that machine's node id. */
    kind: status.isError ? undefined : s?.health?.kind,
    machine: s?.health?.machine,
    host: mdns?.replace(/\.local$/, '') ?? '',
    /** The accounts' week left as the Usage page's header reads it (DaemonStatus.week_left_pct). */
    weekLeft: s?.week_left_pct ?? null,
    /** The accounts' weeks run out before their resets at the pace so far (DaemonStatus.week_short). */
    weekShort: s?.week_short ?? false,
    awake: machine.awake,
    /** Whether the daemon holds the machine awake now (DaemonStatus.keep_awake.held); null from a daemon that does not say. */
    held: s?.keep_awake ? s.keep_awake.held : null,
    setAwake: machine.setAwake,
    paused,
    pending: machine.pending,
  };
}

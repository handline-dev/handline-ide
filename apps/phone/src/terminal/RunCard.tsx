// A run proposal once it started: how long it runs, the last rows of its terminal, and how it ended.
import { useNavigation } from '@react-navigation/native';
import { Keyboard, RotateCw, Square, TriangleAlert, Check } from 'lucide-react-native';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { ago, runOutcome, span } from '@handline/app-core/shared';
import { useWrite } from '@handline/app-data';
import type { Proposal } from '@handline/client';
import { Command } from '#src/requests/ProposalAsk.tsx';
import { TerminalText } from '#src/terminal/TerminalText.tsx';
import { useRunTerminal } from '#src/terminal/useRunTerminal.ts';
import { Button } from '#src/ui/Button.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const LAST = 6;

/** The Stop of a running command. */
export function useStopRun(proposal: number) {
  const stop = useWrite('proposal.stop');
  return { stopping: stop.isPending, stop: () => stop.mutate({ proposal }) };
}

export function RunCard({ p }: { p: Proposal }) {
  const theme = useTheme();
  const nav = useNavigation();
  const run = p.run;
  const running = run?.state === 'running';
  const { stopping, stop } = useStopRun(p.id);
  const live = useRunTerminal(running ? run?.terminal : null);
  if (!run) return null;
  const failed = run.state === 'failed';
  const took = run.started && run.ended ? span(Date.parse(run.ended) - Date.parse(run.started)) : null;
  const rows = running ? live.rows.map((r) => r.text) : (run.output ?? '').split('\n');
  const last = rows.filter((t, i) => t !== '' || i < rows.length - 1).slice(-LAST);
  const open = () => nav.navigate('Run', { proposal: p.id });
  const head = running
    ? `Running · ${ago(run.started)}`
    : failed
      ? `Failed · exit ${run.exit ?? '?'}`
      : run.state === 'stopped'
        ? ['Stopped', runOutcome(p)?.why].filter(Boolean).join(' · ')
        : `Ran · ${took ?? ''}`.replace(/ · $/, '');
  const Mark = running ? RotateCw : failed || run.state === 'stopped' ? TriangleAlert : Check;
  const bad = failed || run.state === 'stopped';
  const showRows = running || failed || run.state === 'stopped';
  return (
    <View style={s.card}>
      <View style={s.head}>
        <Mark size={16} color={bad ? theme.block : theme.muted} />
        <Txt kind="sub" tone={bad ? 'block' : 'muted'} bold style={s.fill}>
          {head}
        </Txt>
        {running && <Button label="Stop" icon={Square} busy={stopping} onPress={stop} style={s.stop} />}
      </View>
      <Command text={run.command} secrets={run.secrets} />
      {showRows && last.length > 0 && (
        <Pressable accessibilityRole="button" accessibilityLabel="Open terminal" onPress={open}>
          <View style={[s.block, { backgroundColor: theme.termBg }]}>
            <TerminalText rows={last} />
            {running && <Keyboard size={18} color={theme.termInk} style={s.key} />}
          </View>
        </Pressable>
      )}
      {!running && showRows && (
        <Pressable accessibilityRole="button" hitSlop={8} onPress={open}>
          <Text style={{ color: theme.link, fontSize: 15 }}>Show all output</Text>
        </Pressable>
      )}
    </View>
  );
}

const s = StyleSheet.create({
  card: { gap: 8 },
  head: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  fill: { flex: 1 },
  stop: { height: 36, paddingHorizontal: 14 },
  block: { borderRadius: 10, padding: 10, minHeight: 40 },
  key: { position: 'absolute', right: 8, bottom: 8 },
});

// A run's whole terminal: its output fills the screen, and what is typed goes to the run.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { useRef, useState } from 'react';
import { InputAccessoryView, Pressable, ScrollView, StyleSheet, TextInput, View, type ScrollViewInstance } from 'react-native';
import { useProposals } from '@handline/app-data';
import { useRunTerminal } from '#src/terminal/useRunTerminal.ts';
import { useStopRun } from '#src/terminal/RunCard.tsx';
import { TerminalText } from '#src/terminal/TerminalText.tsx';
import { notice } from '#src/ui/toasts.ts';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { TextButton } from '#src/ui/Button.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const ACCESSORY = 'run-keys';
type Input = Parameters<ReturnType<typeof useRunTerminal>['send']>[0];

const KEYS: { label: string; input: Input }[] = [
  { label: 'esc', input: { key: 'Escape' } },
  { label: 'tab', input: { key: 'Tab' } },
  { label: '↑', input: { key: 'ArrowUp' } },
  { label: '↓', input: { key: 'ArrowDown' } },
  { label: '←', input: { key: 'ArrowLeft' } },
  { label: '→', input: { key: 'ArrowRight' } },
  { label: '^C', input: { control: 'c' } },
];

export function RunScreen({ route }: StaticScreenProps<{ proposal: number }>) {
  const theme = useTheme();
  const nav = useNavigation();
  const id = route.params.proposal;
  const p = useProposals().data?.proposals.find((x) => x.id === id);
  const running = p?.run?.state === 'running';
  const live = useRunTerminal(p?.run?.terminal && running ? p.run.terminal : null);
  const { stopping, stop } = useStopRun(id);
  const [ctrl, setCtrl] = useState(false);
  const scroll = useRef<ScrollViewInstance>(null);
  const send = (input: Input) => live.send(input).catch(() => notice("Couldn't send that key"));
  const rows = running ? live.rows.map((r) => r.text) : (p?.run?.output ?? '').split('\n');
  const word = p?.run?.command.trim().split(/\s+/)[0]?.split('/').pop() ?? 'Run';
  const typed = (text: string) => {
    if (!text) return;
    if (ctrl) {
      setCtrl(false);
      void send({ control: text.slice(-1) });
    } else void send({ text });
  };
  return (
    <View style={[s.screen, { backgroundColor: theme.termBg }]}>
      <SheetHead
        title={word}
        close={() => nav.goBack()}
        ground={theme.raised}
        right={running ? <TextButton label={stopping ? 'Stopping' : 'Stop'} disabled={stopping} onPress={stop} /> : undefined}
      />
      <ScrollView ref={scroll} style={s.fill} contentContainerStyle={s.body} onContentSizeChange={() => scroll.current?.scrollToEnd()}>
        <TerminalText rows={rows} />
      </ScrollView>
      {running && (
        <>
          <TextInput
            autoFocus
            value=""
            style={s.hidden}
            autoCapitalize="none"
            autoCorrect={false}
            spellCheck={false}
            blurOnSubmit={false}
            inputAccessoryViewID={ACCESSORY}
            editable={live.canSend}
            onChangeText={typed}
            onKeyPress={(e) => e.nativeEvent.key === 'Backspace' && void send({ key: 'Backspace' })}
            onSubmitEditing={() => void send({ key: 'Enter' })}
          />
          <InputAccessoryView nativeID={ACCESSORY}>
            <View style={[s.bar, { backgroundColor: theme.raised }]}>
              {[{ label: 'ctrl', input: null }, ...KEYS].map((k) => (
                <Pressable
                  key={k.label}
                  accessibilityRole="button"
                  accessibilityLabel={k.label}
                  accessibilityState={{ selected: k.input === null && ctrl }}
                  style={[s.key, k.input === null && ctrl && { backgroundColor: theme.accent }]}
                  onPress={() => (k.input ? void send(k.input) : setCtrl(!ctrl))}
                >
                  <Txt kind="meta" bold>
                    {k.label}
                  </Txt>
                </Pressable>
              ))}
            </View>
          </InputAccessoryView>
        </>
      )}
    </View>
  );
}

const s = StyleSheet.create({
  screen: { flex: 1 },
  fill: { flex: 1 },
  body: { padding: 12 },
  hidden: { position: 'absolute', width: 1, height: 1, opacity: 0 },
  bar: { flexDirection: 'row', justifyContent: 'space-around', paddingVertical: 8, paddingHorizontal: 6 },
  key: { minWidth: 38, height: 36, borderRadius: 8, alignItems: 'center', justifyContent: 'center', paddingHorizontal: 6 },
});

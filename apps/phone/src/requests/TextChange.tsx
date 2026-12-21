// What a prompt change does to a text, to read as text: an edited line once with its words marked, the lines that stay folded between.
import { ChevronDown, ChevronUp } from 'lucide-react-native';
import { useMemo, useState, type ReactNode } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { textChange } from '@handline/app-core/requests';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type Block = ReturnType<typeof textChange>['blocks'][number];

/** `before` missing: what the text replaced is not known, so the new one is drawn plain: folded once decided, open while it `waits`. */
export function TextChange({ before, after, waits }: { before?: string; after: string; waits: boolean }) {
  const theme = useTheme();
  const [all, setAll] = useState(false);
  const change = useMemo(() => (before === undefined ? null : textChange(before, after)), [before, after]);
  if (!change) return <Fold lines={after.split('\n')} shown={waits} />;
  const { blocks, first } = change;
  return (
    <View style={[s.end, { borderColor: theme.line }]}>
      {(all || !first ? blocks : first).map((b, i) =>
        'same' in b ? <Fold key={i} lines={b.same} unchanged /> : <Line key={i} parts={b.line} />,
      )}
      {first && <Toggle open={all} label={all ? 'Show less' : 'Show all'} onPress={() => setAll(!all)} />}
    </View>
  );
}

function Line({ parts }: { parts: Extract<Block, { line: unknown }>['line'] }) {
  const theme = useTheme();
  const mark = {
    add: { backgroundColor: `${theme.ok}40` },
    del: { backgroundColor: `${theme.block}26`, color: theme.block, textDecorationLine: 'line-through' },
  } as const;
  return (
    <Row>
      <Txt style={s.text}>
        {parts.map((p, i) => (
          <Text key={i} style={p.mark && mark[p.mark]}>
            {p.text}
          </Text>
        ))}
      </Txt>
    </Row>
  );
}

function Fold({ lines, unchanged = false, shown = false }: { lines: string[]; unchanged?: boolean; shown?: boolean }) {
  const [open, setOpen] = useState(shown);
  const what = `${unchanged ? 'unchanged ' : ''}${lines.length === 1 ? 'line' : 'lines'}`;
  return (
    <>
      <Toggle open={open} label={`${lines.length} ${what}`} onPress={() => setOpen(!open)} />
      {open && (
        <Txt tone="muted" style={s.kept}>
          {lines.join('\n')}
        </Txt>
      )}
    </>
  );
}

function Toggle({ open, label, onPress }: { open: boolean; label: string; onPress: () => void }) {
  const theme = useTheme();
  const Mark = open ? ChevronUp : ChevronDown;
  return (
    <Row>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} onPress={onPress} style={s.toggle}>
        <Mark size={16} color={theme.muted} />
        <Txt kind="sub" tone="muted">
          {label}
        </Txt>
      </Pressable>
    </Row>
  );
}

const Row = ({ children }: { children: ReactNode }) => {
  const theme = useTheme();
  return <View style={[s.row, { borderColor: theme.line }]}>{children}</View>;
};

/** The change's place while it is read. */
export function ChangeLoading() {
  const theme = useTheme();
  return (
    <View accessible accessibilityLabel="Reading the change" style={s.loading}>
      <View style={[s.bar, { backgroundColor: theme.line }]} />
      <View style={[s.bar, s.short, { backgroundColor: theme.line }]} />
    </View>
  );
}

const s = StyleSheet.create({
  end: { marginTop: 4, borderBottomWidth: StyleSheet.hairlineWidth },
  row: { borderTopWidth: StyleSheet.hairlineWidth },
  text: { paddingVertical: 10 },
  kept: { paddingBottom: 10 },
  toggle: { flexDirection: 'row', alignItems: 'center', gap: 6, minHeight: 44 },
  loading: { gap: 12, paddingVertical: 6 },
  bar: { height: 12, borderRadius: 4, width: '92%' },
  short: { width: '70%' },
});

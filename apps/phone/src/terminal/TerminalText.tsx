import { StyleSheet, Text } from 'react-native';
import { useTheme } from '#src/ui/theme.ts';

/** Terminal rows as plain monospace text. */
export function TerminalText({ rows }: { rows: string[] }) {
  const theme = useTheme();
  return (
    <Text style={[s.mono, { color: theme.termInk }]} numberOfLines={rows.length}>
      {rows.join('\n')}
    </Text>
  );
}

const s = StyleSheet.create({ mono: { fontFamily: 'Menlo', fontSize: 12, lineHeight: 16 } });

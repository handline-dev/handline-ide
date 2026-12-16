import { StyleSheet, Text, type TextProps } from 'react-native';
import { useTheme, type Theme } from '#src/ui/theme.ts';

type Kind = 'title' | 'head' | 'body' | 'sub' | 'meta';
type Tone = { [K in keyof Theme]: Theme[K] extends string ? K : never }[keyof Theme];

/** Text at one of iOS's own steps, in a colour of the tokens. */
export function Txt({ kind = 'body', tone = 'ink', bold, style, ...rest }: TextProps & { kind?: Kind; tone?: Tone; bold?: boolean }) {
  const theme = useTheme();
  return <Text {...rest} style={[s[kind], { color: theme[tone] }, bold && s.bold, style]} />;
}

const s = StyleSheet.create({
  title: { fontSize: 22, lineHeight: 28, fontWeight: '700' },
  head: { fontSize: 17, lineHeight: 22, fontWeight: '600' },
  body: { fontSize: 17, lineHeight: 23 },
  sub: { fontSize: 15, lineHeight: 20 },
  meta: { fontSize: 13, lineHeight: 18 },
  bold: { fontWeight: '600' },
});

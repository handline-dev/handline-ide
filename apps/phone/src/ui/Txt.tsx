import { StyleSheet, Text, type TextProps } from 'react-native';
import { useTheme, type Theme } from '#src/ui/theme.ts';

type Kind = 'title' | 'head' | 'body' | 'sub' | 'meta';
type Tone = { [K in keyof Theme]: Theme[K] extends string ? K : never }[keyof Theme];

/** The height of a line of each kind, `prose` a message's or a description's and `code` a file's: what stands in for a line has it too. */
export const LINE_HEIGHT = { title: 28, head: 22, body: 23, prose: 24, sub: 20, meta: 18, code: 18 } as const;

/** Text at one of iOS's own steps, in a colour of the tokens. */
export function Txt({ kind = 'body', tone = 'ink', bold, style, ...rest }: TextProps & { kind?: Kind; tone?: Tone; bold?: boolean }) {
  const theme = useTheme();
  return <Text {...rest} style={[s[kind], { color: theme[tone] }, bold && s.bold, style]} />;
}

const s = StyleSheet.create({
  title: { fontSize: 22, lineHeight: LINE_HEIGHT.title, fontWeight: '700' },
  head: { fontSize: 17, lineHeight: LINE_HEIGHT.head, fontWeight: '600' },
  body: { fontSize: 17, lineHeight: LINE_HEIGHT.body },
  sub: { fontSize: 15, lineHeight: LINE_HEIGHT.sub },
  meta: { fontSize: 13, lineHeight: LINE_HEIGHT.meta },
  bold: { fontWeight: '600' },
});

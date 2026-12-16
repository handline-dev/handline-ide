// Markdown drawn with native text, parsed by the same parser the web uses (marked's lexer).
import { memo, type ReactNode } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { lexer, type Token, type Tokens } from 'marked';
import { attachmentOf } from '@handline/app-core/shared';
import { Picture } from '#src/Picture.tsx';

/** The attachment a picture pasted into a text names; any other picture stays as its words, so a text makes the phone ask no server. */
const pastedId = (t: Token): string | null => (t.type === 'image' ? attachmentOf((t as Tokens.Image).href) : null);

const inline = (tokens: Token[] | undefined, key = ''): ReactNode[] =>
  (tokens ?? []).map((t, i) => {
    const k = `${key}${i}`;
    switch (t.type) {
      case 'strong':
        return (
          <Text key={k} style={m.b}>
            {inline((t as Tokens.Strong).tokens, k)}
          </Text>
        );
      case 'em':
        return (
          <Text key={k} style={m.i}>
            {inline((t as Tokens.Em).tokens, k)}
          </Text>
        );
      case 'codespan':
        return (
          <Text key={k} style={m.code}>
            {(t as Tokens.Codespan).text}
          </Text>
        );
      case 'link':
        return (
          <Text key={k} style={m.a}>
            {inline((t as Tokens.Link).tokens, k)}
          </Text>
        );
      case 'br':
        return '\n';
      case 'text': {
        const x = t as Tokens.Text;
        return x.tokens ? <Text key={k}>{inline(x.tokens, k)}</Text> : x.text;
      }
      default:
        return 'raw' in t ? t.raw : '';
    }
  });

const block = (t: Token, k: string): ReactNode => {
  switch (t.type) {
    case 'heading':
      return (
        <Text key={k} style={m.h}>
          {inline((t as Tokens.Heading).tokens, k)}
        </Text>
      );
    case 'paragraph': {
      const p = t as Tokens.Paragraph;
      const words = p.tokens.filter((x) => !pastedId(x));
      const pictures = p.tokens.flatMap((x) => pastedId(x) ?? []);
      return (
        <View key={k} style={m.box}>
          {words.some((x) => x.raw.trim()) && <Text style={m.p}>{inline(words, k)}</Text>}
          {pictures.map((id, i) => (
            <Picture key={`${i}${id}`} id={id} />
          ))}
        </View>
      );
    }
    case 'code':
      return (
        <Text key={k} style={m.pre}>
          {(t as Tokens.Code).text}
        </Text>
      );
    case 'list':
      return (
        <View key={k}>
          {(t as Tokens.List).items.map((it, i) => (
            <Text key={i} style={m.p}>
              {'• '}
              {inline(
                it.tokens.flatMap((x) => ('tokens' in x && x.tokens ? x.tokens : [x])),
                `${k}-${i}`,
              )}
            </Text>
          ))}
        </View>
      );
    case 'blockquote':
      return (
        <View key={k} style={m.quote}>
          {(t as Tokens.Blockquote).tokens.map((x, i) => block(x, `${k}-${i}`))}
        </View>
      );
    case 'hr':
      return <View key={k} style={m.hr} />;
    case 'space':
      return null;
    default:
      return (
        <Text key={k} style={m.p}>
          {'raw' in t ? t.raw : ''}
        </Text>
      );
  }
};

export const Markdown = memo(function Markdown({ text }: { text: string }) {
  return <View style={m.box}>{lexer(text).map((t, i) => block(t, `${i}`))}</View>;
});

const m = StyleSheet.create({
  box: { gap: 6 },
  p: { fontSize: 15, lineHeight: 21, color: '#111' },
  h: { fontSize: 17, fontWeight: '700', color: '#111' },
  b: { fontWeight: '700' },
  i: { fontStyle: 'italic' },
  a: { color: '#2563eb' },
  code: { fontFamily: 'Menlo', fontSize: 13, backgroundColor: '#f1f1f1' },
  pre: { fontFamily: 'Menlo', fontSize: 12, backgroundColor: '#f5f5f5', padding: 8, borderRadius: 6 },
  quote: { borderLeftWidth: 3, borderColor: '#ddd', paddingLeft: 8 },
  hr: { height: StyleSheet.hairlineWidth, backgroundColor: '#ccc' },
});

// Markdown drawn with native text, read by the parser the Mac app uses (marked's lexer), so no HTML in a text is ever run.
import { useNavigation } from '@react-navigation/native';
import { lexer, type Token, type Tokens } from 'marked';
import { createContext, Fragment, memo, useContext, type ReactNode } from 'react';
import { ScrollView, StyleSheet, Text, View } from 'react-native';
import { attachmentOf, linkIn, linkParts, renderRefs } from '@handline/app-core/shared';
import { port, useDirectory } from '@handline/app-data';
import { isLoopbackHost } from '@handline/client';
import { Thumbs } from '#src/ui/Pictures.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { LINE_HEIGHT } from '#src/ui/Txt.tsx';

/** Where a file a text names is: in a task's changes, or as an agent has it. */
export const FilesOf = createContext<{ task?: number; agent?: string } | null>(null);

/** `pictures` false leaves the pasted pictures out: they are drawn beside the text. `selectable` false leaves a hold on the words to
 * the menu around them. */
export const Markdown = memo(function Markdown({
  text,
  pictures = true,
  selectable = true,
}: {
  text: string;
  pictures?: boolean;
  selectable?: boolean;
}) {
  const dir = useDirectory();
  const shown = renderRefs(dir, text);
  return (
    <WithPictures.Provider value={pictures}>
      <Selectable.Provider value={selectable}>
        <View style={m.blocks}>
          <Blocks tokens={lexer(shown, { gfm: true, breaks: true })} />
        </View>
      </Selectable.Provider>
    </WithPictures.Provider>
  );
});
const WithPictures = createContext(true);
const Selectable = createContext(true);

function Blocks({ tokens }: { tokens: Token[] }) {
  return tokens.map((t, i) => <Block key={i} t={t} />);
}

/** The attachment a picture pasted into a text names; any other picture stays as its words, so a text makes the phone ask no server. */
const pasted = (t: Token): string | null => (t.type === 'image' ? attachmentOf((t as Tokens.Image).href) : null);

function Block({ t }: { t: Token }): ReactNode {
  const theme = useTheme();
  const selectable = useContext(Selectable);
  switch (t.type) {
    case 'heading':
      return <Words tokens={t.tokens} style={(t as Tokens.Heading).depth < 3 ? m.h1 : m.h2} />;
    case 'paragraph':
      return <Paragraph tokens={t.tokens ?? []} />;
    case 'code':
      // A marked picture's places are for the agent; the numbered lines above say them to a person.
      if ((t as Tokens.Code).lang === 'marks') return null;
      return (
        <ScrollView horizontal style={[m.pre, { backgroundColor: theme.codeBg }]} contentContainerStyle={m.preIn}>
          <Text selectable={selectable} style={[m.mono, { color: theme.codeInk }]}>
            {(t as Tokens.Code).text}
          </Text>
        </ScrollView>
      );
    case 'list':
      return <List list={t as Tokens.List} />;
    case 'blockquote':
      return (
        <View style={[m.quote, { borderColor: theme.lineStrong }]}>
          <Blocks tokens={t.tokens ?? []} />
        </View>
      );
    case 'hr':
      return <View style={{ height: StyleSheet.hairlineWidth, backgroundColor: theme.lineStrong }} />;
    case 'table':
      return <Table table={t as Tokens.Table} />;
    case 'space':
      return null;
    default:
      return 'tokens' in t && t.tokens ? <Words tokens={t.tokens} /> : <Words tokens={[{ type: 'text', raw: t.raw, text: t.raw }]} />;
  }
}

const gap = (t: Token) => t.type === 'br' || !t.raw.trim();

/** A paragraph's words, then the pictures pasted into it as one row. */
function Paragraph({ tokens }: { tokens: Token[] }) {
  const draws = useContext(WithPictures);
  const ids = tokens.flatMap((x) => pasted(x) ?? []);
  const words = tokens.filter((x) => !pasted(x));
  while (words.length && gap(words[words.length - 1])) words.pop(); // the breaks the pictures stood on go with them
  return (
    <>
      {words.length > 0 && <Words tokens={words} />}
      {draws && <Thumbs ids={ids} />}
    </>
  );
}

function List({ list }: { list: Tokens.List }) {
  const theme = useTheme();
  return (
    <View style={m.list}>
      {list.items.map((item, i) => {
        // Its own number as written: 2) stays 2).
        const number = /^\s*(?<n>\d+[.)])\s/.exec(item.raw)?.groups?.n;
        const box = item.checked ? '☑' : '☐';
        const mark = item.task ? box : (number ?? '•');
        return (
          <View key={i} style={m.item}>
            <Text style={[m.p, { color: theme.ink }, number ? m.number : m.bullet]}>{mark}</Text>
            <View style={m.itemBody}>
              <Blocks tokens={item.tokens} />
            </View>
          </View>
        );
      })}
    </View>
  );
}

function Table({ table }: { table: Tokens.Table }) {
  const theme = useTheme();
  const row = (cells: Tokens.TableCell[], key: string, { head = false } = {}) => (
    <View key={key} style={[m.tr, { borderColor: theme.line }]}>
      {cells.map((c, i) => (
        <View key={i} style={m.td}>
          <Words tokens={c.tokens} style={head ? m.th : m.cell} />
        </View>
      ))}
    </View>
  );
  return (
    <ScrollView horizontal>
      <View>
        {row(table.header, 'head', { head: true })}
        {table.rows.map((r, i) => row(r, String(i)))}
      </View>
    </ScrollView>
  );
}

function Words({ tokens, style }: { tokens?: Token[]; style?: object }) {
  const theme = useTheme();
  const selectable = useContext(Selectable);
  return (
    <Text selectable={selectable} style={[m.p, { color: theme.ink }, style]}>
      <Spans tokens={tokens} />
    </Text>
  );
}

function Spans({ tokens }: { tokens?: Token[] }) {
  return (tokens ?? []).map((t, i) => (
    <Fragment key={i}>
      <Span t={t} />
    </Fragment>
  ));
}

function Span({ t }: { t: Token }): ReactNode {
  const theme = useTheme();
  switch (t.type) {
    case 'strong':
      return (
        <Text style={m.b}>
          <Spans tokens={t.tokens} />
        </Text>
      );
    case 'em':
      return (
        <Text style={m.i}>
          <Spans tokens={t.tokens} />
        </Text>
      );
    case 'del':
      return (
        <Text style={[m.del, { color: theme.muted }]}>
          <Spans tokens={t.tokens} />
        </Text>
      );
    case 'codespan':
      return (
        <Text style={[m.code, { backgroundColor: theme.raised }]}>
          <Opens target={t.text}>{t.text}</Opens>
        </Text>
      );
    case 'br':
      return '\n';
    case 'link':
      return <Opens target={(t as Tokens.Link).href}>{(t as Tokens.Link).text}</Opens>;
    case 'text':
      return 'tokens' in t && t.tokens ? <Spans tokens={t.tokens} /> : <Linked text={t.text} />;
    case 'escape':
      return (t as Tokens.Escape).text;
    default:
      return <Linked text={t.raw} />;
  }
}

/** Words with each task, web address and path in them opening it. */
function Linked({ text }: { text: string }) {
  return linkParts(text).map((part, i) =>
    i % 2 ? (
      <Opens key={i} target={part}>
        {part}
      </Opens>
    ) : (
      part
    ),
  );
}

/** An http address on the agent's own machine, which opens in the app's page view and not in the phone's browser. */
function isLoopbackPage(url: string): boolean {
  try {
    const u = new URL(url);
    return u.protocol === 'http:' && isLoopbackHost(u.hostname);
  } catch {
    return false;
  }
}

function Opens({ target, children }: { target: string; children: ReactNode }) {
  const nav = useNavigation();
  const files = useContext(FilesOf);
  const theme = useTheme();
  const link = linkIn(target);
  if (!link || (link.kind === 'file' && !files)) return children;
  const open = () => {
    if (link.kind === 'web' && files?.agent && isLoopbackPage(link.url)) nav.navigate('Page', { agent: files.agent, url: link.url });
    else if (link.kind === 'web') port().openUrl(link.url);
    else if (link.kind === 'task') nav.navigate('Task', { task: Number(link.id.slice(1)) });
    else nav.navigate('File', { path: link.path, ...files });
  };
  return (
    <Text accessibilityRole="link" suppressHighlighting={false} onPress={open} style={{ color: theme.link }}>
      {children}
    </Text>
  );
}

const m = StyleSheet.create({
  blocks: { gap: 10 },
  p: { fontSize: 17, lineHeight: LINE_HEIGHT.prose },
  h1: { fontSize: 20, lineHeight: 26, fontWeight: '700' },
  h2: { fontWeight: '700' },
  b: { fontWeight: '700' },
  i: { fontStyle: 'italic' },
  del: { textDecorationLine: 'line-through' },
  code: { fontFamily: 'Menlo', fontSize: 14.5 },
  mono: { fontFamily: 'Menlo', fontSize: 13, lineHeight: 19 },
  pre: { borderRadius: 10 },
  preIn: { padding: 12 },
  quote: { borderLeftWidth: 3, paddingLeft: 12, gap: 8 },
  list: { gap: 4 },
  item: { flexDirection: 'row', gap: 8 },
  bullet: { width: 14, textAlign: 'center' },
  number: { minWidth: 22 },
  /** Not `flex: 1`: that counts the words as no width, and a bubble sized by its words shrinks to the numbers. */
  itemBody: { flexGrow: 1, flexShrink: 1, gap: 4 },
  tr: { flexDirection: 'row', borderBottomWidth: StyleSheet.hairlineWidth },
  td: { width: 150, paddingVertical: 6, paddingRight: 12 },
  th: { fontSize: 15, lineHeight: 20, fontWeight: '600' },
  cell: { fontSize: 15, lineHeight: 20 },
});

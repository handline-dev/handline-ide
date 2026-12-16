// What a task asks the person, whole: what changed, the pictures, then the words.
import { useNavigation } from '@react-navigation/native';
import { ChevronDown, ChevronRight } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { foundersTurn } from '@handline/app-core/tasks';
import { useMe } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { picturesOf } from '#src/task/taskPictures.ts';
import { FileLinks } from '#src/ui/FileLinks.tsx';
import { FilesOf, Markdown } from '#src/ui/Markdown.tsx';
import { Pager } from '#src/ui/Pictures.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** `asked`: its words in the list of what waits, for one the task itself keeps no question of. */
export function Ask({ t, asked }: { t: TaskDetail; asked: string | null }) {
  const nav = useNavigation();
  const me = useMe();
  const review = t.review?.ready ? t.review : null;
  const turn = foundersTurn(t, me) ? t.turns?.at(-1) : undefined;
  const said = t.comments.find((c) => c.id === (review ? review.comment : turn?.comment));
  const words = [said?.text, turn?.ask, asked, t.body].find((w) => w?.trim()) ?? '';
  const pictures = picturesOf({ text: words, files: said?.files });
  const drafts = t.subtasks.filter((x) => x.state === 'draft');
  return (
    <FilesOf.Provider value={{ task: t.id, agent: t.to }}>
      <View style={s.ask}>
        <View style={s.head}>
          <Pressable accessibilityRole="link" hitSlop={10} onPress={() => nav.navigate('Task', { task: t.id })} style={s.number}>
            <Txt kind="sub" tone="muted">{`T${t.id}`}</Txt>
          </Pressable>
          <Txt kind="title">{t.title}</Txt>
        </View>
        {review?.summary && <Summary summary={review.summary} />}
        {review?.summary && <Pager ids={pictures} />}
        {review?.summary ? <Notes text={words} /> : <Markdown text={words} pictures={false} />}
        {!review?.summary && <Pager ids={pictures} />}
        <FileLinks files={(said?.files ?? []).filter((f) => !f.gone)} />
        {drafts.map((d) => (
          <Pressable key={d.id} accessibilityRole="link" onPress={() => nav.navigate('Task', { task: d.id })}>
            <Txt kind="sub">
              <Txt kind="sub" tone="link">{`T${d.id}`}</Txt>
              {`  ${d.title}`}
            </Txt>
          </Pressable>
        ))}
      </View>
    </FilesOf.Provider>
  );
}

type Summed = NonNullable<NonNullable<TaskDetail['review']>['summary']>;

function Summary({ summary }: { summary: Summed }) {
  const rows = [
    ['Before', summary.before],
    ['Why', summary.why],
    ['Now', summary.now],
  ];
  return (
    <View style={s.summary}>
      <Txt bold>{summary.line}</Txt>
      {rows.map(
        ([label, text]) =>
          text && (
            <View key={label} style={s.row}>
              <Txt kind="sub" tone="muted" style={s.label}>
                {label}
              </Txt>
              <Txt kind="sub" style={s.fill}>
                {text}
              </Txt>
            </View>
          ),
      )}
    </View>
  );
}

/** The agent's own note, folded under the summary. */
function Notes({ text }: { text: string }) {
  const theme = useTheme();
  const [open, setOpen] = useState(false);
  const Mark = open ? ChevronDown : ChevronRight;
  if (!text.trim()) return null;
  return (
    <View style={s.notes}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        hitSlop={10}
        onPress={() => setOpen(!open)}
        style={s.fold}
      >
        <Mark size={16} color={theme.muted} />
        <Txt kind="sub" tone="muted">
          Agent notes
        </Txt>
      </Pressable>
      {open && <Markdown text={text} pictures={false} />}
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  ask: { gap: 14 },
  head: { gap: 2 },
  number: { alignSelf: 'flex-start' },
  summary: { gap: 6 },
  row: { flexDirection: 'row', gap: 12 },
  label: { width: 52 },
  notes: { gap: 10 },
  fold: { flexDirection: 'row', alignItems: 'center', gap: 4 },
});

// What a task asks the person, whole: what changed, the pictures, then the words.
import { useNavigation } from '@react-navigation/native';
import { Pressable, StyleSheet, View } from 'react-native';
import type { TaskDetail } from '@handline/client';
import type { Asked } from '#src/task/thread.ts';
import { picturesOf } from '#src/task/taskPictures.ts';
import { FileLinks } from '#src/ui/FileLinks.tsx';
import { FilesOf, Markdown } from '#src/ui/Markdown.tsx';
import { Pager } from '#src/ui/Pictures.tsx';
import { Txt } from '#src/ui/Txt.tsx';

export function Ask({ t, asked }: { t: TaskDetail; asked: Asked }) {
  const nav = useNavigation();
  const { comment, words, review } = asked;
  const summary = review?.summary;
  const pictures = picturesOf({ text: words, files: comment?.files });
  const drafts = t.subtasks.filter((x) => x.state === 'draft');
  return (
    <FilesOf.Provider value={{ task: t.id, agent: t.to }}>
      <View style={s.ask}>
        <TaskTitle t={t} />
        {summary && <Summary summary={summary} />}
        {summary ? <Pager ids={pictures} /> : <Markdown text={words} pictures={false} />}
        {!summary && <Pager ids={pictures} />}
        <FileLinks files={(comment?.files ?? []).filter((f) => !f.gone)} />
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

export const TaskTitle = ({ t }: { t: TaskDetail }) => (
  <View style={s.head}>
    <Txt kind="sub" tone="muted">{`T${t.id}`}</Txt>
    <Txt kind="title">{t.title}</Txt>
  </View>
);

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

const s = StyleSheet.create({
  fill: { flex: 1 },
  ask: { gap: 14 },
  head: { gap: 2 },
  summary: { gap: 6 },
  row: { flexDirection: 'row', gap: 12 },
  label: { width: 52 },
});

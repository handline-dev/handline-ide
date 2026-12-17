import { useNavigation } from '@react-navigation/native';
import { FlatList, Pressable, StyleSheet, View } from 'react-native';
import { askerName, decidedTitle, proposalTitle, turnKey, waitingMark } from '@handline/app-core/requests';
import { agoOrDate, findImageRefs, promptHead, plainRefs, previewText, YOUR_TURN } from '@handline/app-core/shared';
import { useDirectory, useNameOf, useRequests, useTask } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { RequestsViewRow } from '@handline/client';
import { AllAnswered } from '#src/requests/AllAnswered.tsx';
import { picturesOf } from '#src/task/taskPictures.ts';
import { Face } from '#src/ui/Face.tsx';
import { Thumbs } from '#src/ui/Pictures.tsx';
import { Waiting } from '#src/ui/Screen.tsx';
import { SIDE, useTheme, wash, type Theme } from '#src/ui/theme.ts';
import { useLost } from '#src/ui/Toast.tsx';
import { Txt } from '#src/ui/Txt.tsx';

/** What waits on the person, newest first. */
export function Requests() {
  const r = useRequests();
  const lost = useLost();
  const theme = useTheme();
  return (
    <FlatList
      contentInsetAdjustmentBehavior="automatic"
      style={{ backgroundColor: theme.bg }}
      contentContainerStyle={lost && s.dim}
      data={r.turn}
      keyExtractor={turnKey}
      renderItem={({ item }) => <Row p={item} />}
      ListEmptyComponent={r.loaded ? <AllAnswered /> : <Waiting failed={r.failed} retry={() => void r.retry()} />}
    />
  );
}

/** A row's title and the line under it: a command by why it is asked, over the command. */
export function useRowWords(): (p: RequestsViewRow) => { title: string; line: string } {
  const dir = useDirectory();
  const nameOf = useNameOf();
  return (p) => {
    const x = p.proposal;
    if (x?.run) return { title: decidedTitle(x, nameOf, (t) => plainRefs(dir, t)), line: x.run.command };
    if (x) return { title: proposalTitle(x, nameOf), line: previewText(dir, x.reason) };
    if (p.prompt) {
      const head = promptHead(p.prompt);
      return { title: previewText(dir, head.title), line: head.line };
    }
    return { title: previewText(dir, p.title), line: previewText(dir, p.ask) };
  };
}

/** Each mark's colour: the word says which it is. */
const markLook = (mark: string, t: Theme): { ink: string; ground: string } => {
  if (mark === 'Approve') return { ink: t.link, ground: t.accentWash };
  const ink = mark === 'Run' ? t.ok : t.wait;
  return { ink, ground: wash(ink) };
};

function Row({ p }: { p: RequestsViewRow }) {
  const nav = useNavigation();
  const theme = useTheme();
  const nameOf = useNameOf();
  const now = useNow();
  const { title, line } = useRowWords()(p);
  const mark = waitingMark(p);
  const look = markLook(mark, theme);
  const asker = askerName(p, { proposal: p.proposal, nameOf });
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${mark === YOUR_TURN ? '' : `${mark}, `}${title}, ${asker}`}
      onPress={() => nav.navigate('Item', { row: turnKey(p) })}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <Face who={p.proposal?.requested_by ?? p.agent ?? ''} size={40} />
      <View style={s.words}>
        <View style={s.meta}>
          <Txt kind="meta" tone="muted" numberOfLines={1} style={s.shrink}>
            {`${asker} · ${agoOrDate(p.last_at, now)}`}
          </Txt>
          <View style={[s.mark, { backgroundColor: look.ground }]}>
            <Txt kind="meta" bold style={{ color: look.ink }}>
              {mark}
            </Txt>
          </View>
        </View>
        <Txt kind="head" numberOfLines={p.prompt ? 2 : 1}>
          {title}
        </Txt>
        {!!line && (
          <Txt kind="sub" tone="muted" numberOfLines={1}>
            {line}
          </Txt>
        )}
        <RowPictures p={p} />
      </View>
    </Pressable>
  );
}

/** Up to three of the pictures it is asked with. A finished task's are its comment's, which only the task itself lists. */
function RowPictures({ p }: { p: RequestsViewRow }) {
  if (p.need === 'approval' && p.task !== null) return <ReadyPictures task={p.task} />;
  return <Pictures ids={findImageRefs(p.ask ?? '').map((x) => x.id)} />;
}
function ReadyPictures({ task }: { task: number }) {
  const t = useTask(task).data;
  return <Pictures ids={picturesOf(t?.comments.find((c) => c.id === t.review?.comment))} />;
}
const Pictures = ({ ids }: { ids: string[] }) =>
  ids.length > 0 && (
    <View style={s.pictures}>
      <Thumbs ids={ids} show={3} width={64} />
    </View>
  );

const s = StyleSheet.create({
  dim: { opacity: 0.45 },
  row: { flexDirection: 'row', gap: 12, paddingHorizontal: SIDE, paddingVertical: 12, borderBottomWidth: StyleSheet.hairlineWidth },
  words: { flex: 1, gap: 2 },
  meta: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  shrink: { flexShrink: 1 },
  mark: { borderRadius: 6, paddingHorizontal: 7, paddingVertical: 1 },
  pictures: { paddingTop: 6 },
});

import { bytesText, keptMarks, markedText, markStarts } from '@handline/app-core/shared';
import { ArrowUp, File, Plus, RotateCw, Square, X } from 'lucide-react-native';
import { useNavigation } from '@react-navigation/native';
import { useContext, useEffect, useState, type ReactNode, type RefObject } from 'react';
import { ActivityIndicator, Image, Pressable, ScrollView, StyleSheet, TextInput, View, type TextInputInstance } from 'react-native';
import Animated, { FadeIn, FadeOut, LinearTransition } from 'react-native-reanimated';
import { makeFiles, rememberAttachment, useDraft } from '@handline/app-data';
import { tellTooMany, usePictures } from '#src/chat/pictures.ts';
import type { MarkedFiles } from '#src/marks/Baker.tsx';
import { ClusterId } from '#src/shell/clusterId.ts';
import { clearMarked, dropMarked, giveBackMarked, useMarked, type Marked } from '#src/marks/held.ts';
import { notice } from '#src/ui/toasts.ts';
import { Thumb } from '#src/ui/Pictures.tsx';
import { RoundButton } from '#src/ui/Button.tsx';
import { typedInk, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

interface Props {
  /** Whose unsent words and pictures it holds: an agent's key, or `task:<id>`. */
  box: string;
  placeholder: string;
  /** Words it opens with when it holds none. */
  initial?: string;
  /** One that may not go (an Undo, a refusal) answers whether it went: with false the words, the pictures and their notes are in the box again.
   *  It calls `letGo` once it is on its way: from then the phone keeps no copy of the pictures for a restart, which would send them twice. */
  onSend: (text: string, pictures: string[], letGo: () => void) => void | Promise<boolean>;
  /** Takes a message with marked pictures at once, not after their marks are drawn in: `pictures` as they are, and `from`, what
   *  the message's own are made from. */
  onSendMarked?: (text: string, pictures: string[], from: MarkedFiles) => void;
  /** Shows Stop in place of Send while nothing is written. */
  stop?: () => void;
  above?: ReactNode;
  /** In place of the round Send: a button with its word, on a row under the words. */
  sendAs?: (send: { press: () => void; disabled: boolean }) => ReactNode;
  autoFocus?: boolean;
  /** The words' field, for a screen that opens the keyboard on it. */
  field?: RefObject<TextInputInstance | null>;
  /** False where an answer takes words alone. */
  withPictures?: boolean;
  /** Sends with nothing written too. */
  mayBeEmpty?: boolean;
  /** Inside content that has its own margins. */
  flush?: boolean;
}

/** The box a person writes in: + for pictures, the words, and one round button. */
export function Composer(p: Props) {
  const {
    box,
    placeholder,
    initial,
    onSend,
    onSendMarked,
    stop,
    above,
    sendAs,
    autoFocus = false,
    field,
    withPictures = true,
    mayBeEmpty = false,
    flush = false,
  } = p;
  const theme = useTheme();
  const nav = useNavigation();
  const [text, setText] = useDraft(box);
  const pictures = usePictures(box);
  useEffect(() => {
    if (initial && !text) setText(initial);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const marked = useMarked(box);
  const cluster = useContext(ClusterId);
  const [baking, setBaking] = useState(false);
  // One marked up goes out as its marked copy: the picture itself waits behind the chip, back in its place when the marks are taken off.
  const isMarked = (id?: string) => marked.some((m) => m.id === id);
  const plain = pictures.drafts.filter((d) => !isMarked(d.attachment?.id));
  const empty = !text.trim() && !pictures.drafts.length && !marked.length;
  const disabled = (empty && !mayBeEmpty) || pictures.busy || baking;
  const send = async () => {
    if (pictures.over) return tellTooMany();
    const words = markedText(
      text.trim(),
      marked.map((m) => m.marks),
    );
    let ids = pictures.ids.filter((id) => !isMarked(id));
    let from: MarkedFiles | undefined;
    if (marked.length && onSendMarked) {
      from = { marked, plain: plain.flatMap((d) => d.attachment ?? []) };
      ids = [...marked.map((m) => m.id), ...ids];
      // One marked in the chat was not uploaded here: the message shows it by its id.
      for (const { id } of marked)
        if (!pictures.ids.includes(id)) rememberAttachment({ id, name: 'marked.png', mime: 'image/png', bytes: 0 });
    } else if (marked.length) {
      setBaking(true);
      try {
        ids = [...(await makeFiles(cluster, { marked, plain: [] } satisfies MarkedFiles)).map((a) => a.id), ...ids];
      } catch (e) {
        notice(e instanceof Error ? e.message : String(e));
        return;
      } finally {
        setBaking(false);
      }
    }
    if (marked.length) clearMarked(box);
    const out = pictures.takeOut();
    const went = from ? onSendMarked?.(words, ids, from) : onSend(words, ids, out.gone);
    setText('');
    if (!went) return out.gone();
    if (await went) return;
    // What was written meanwhile stays, after it.
    setText((now) => [text, now].filter(Boolean).join('\n\n'));
    out.back();
    giveBackMarked(box, marked);
  };
  const press = () => void send();
  const add = withPictures && <RoundButton label="Add a picture" icon={Plus} size={36} onPress={() => nav.navigate('Attach', { box })} />;
  const starts = markStarts(marked.map((m) => m.marks));
  const strip = (pictures.drafts.length > 0 || marked.length > 0) && (
    <Animated.View entering={FadeIn} exiting={FadeOut}>
      <ScrollView horizontal keyboardShouldPersistTaps="always" contentContainerStyle={s.pictures}>
        {marked.map((m, i) => (
          <MarkedChip
            key={m.id}
            box={box}
            picture={m}
            from={starts[i]}
            remove={() => {
              const own = pictures.drafts.find((d) => d.attachment?.id === m.id);
              if (own) pictures.remove(own.key);
              dropMarked(box, m.id);
            }}
          />
        ))}
        {plain.map((d) => (
          <Animated.View key={d.key} entering={FadeIn} exiting={FadeOut} layout={LinearTransition}>
            <Picture box={box} draft={d} retry={() => pictures.retry(d.key)} remove={() => pictures.remove(d.key)} />
          </Animated.View>
        ))}
      </ScrollView>
    </Animated.View>
  );
  const input = (
    <TextInput
      ref={field}
      accessibilityLabel={placeholder}
      style={[s.input, { color: typedInk }]}
      value={text}
      onChangeText={setText}
      placeholder={placeholder}
      placeholderTextColor={theme.hint}
      multiline
      // iOS measures the box before it takes words set from here, so one emptied on Send could keep the height of what was in it.
      numberOfLines={text ? undefined : 1}
      autoFocus={autoFocus}
    />
  );
  return (
    <View style={[s.bar, { borderColor: theme.line, backgroundColor: theme.bg }, flush && s.flush]}>
      {above}
      {sendAs ? (
        <>
          {strip}
          <TextInput
            accessibilityLabel={placeholder}
            style={[s.box, s.wide, { borderColor: theme.lineStrong, color: typedInk }]}
            value={text}
            onChangeText={setText}
            placeholder={placeholder}
            placeholderTextColor={theme.hint}
            multiline
            autoFocus={autoFocus}
          />
          <View style={s.line}>
            {add}
            <View style={s.answer}>{sendAs({ press, disabled })}</View>
          </View>
        </>
      ) : (
        <View style={s.line}>
          {add}
          <View style={[s.shell, { borderColor: theme.lineStrong }]}>
            {strip}
            <View style={s.typing}>
              {input}
              {stop && empty ? (
                <RoundButton label="Stop" icon={Square} solid size={32} ground={theme.ink} ink={theme.bg} onPress={stop} />
              ) : (
                <RoundButton label="Send" icon={ArrowUp} size={32} tone="primary" disabled={disabled} onPress={press} />
              )}
            </View>
          </View>
        </View>
      )}
    </View>
  );
}

/** A picture marked up for this message: its small copy, how many notes it carries; a tap opens it with its marks. */
function MarkedChip({ box, picture, from, remove }: { box: string; picture: Marked; from: number; remove: () => void }) {
  const nav = useNavigation();
  const theme = useTheme();
  const n = keptMarks(picture.marks).length;
  return (
    <View>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Edit the notes on this picture"
        onPress={() => nav.navigate('Pictures', { ids: [picture.id], at: 0, box })}
        style={[s.picture, s.chip, { borderColor: theme.lineStrong }]}
      >
        <Thumb id={picture.id} />
      </Pressable>
      <View style={[s.count, { backgroundColor: theme.accent }]} pointerEvents="none">
        <Txt kind="meta" style={{ color: theme.accentInk }}>
          {n > 1 ? `${from + 1}–${from + n}` : String(from + 1)}
        </Txt>
      </View>
      <Pressable accessibilityRole="button" accessibilityLabel="Remove the marked picture" hitSlop={10} onPress={remove} style={s.remove}>
        <X size={14} color="#ffffff" />
      </Pressable>
    </View>
  );
}

type Draft = ReturnType<typeof usePictures>['drafts'][number];

/** A picture or file going with the message; a tap on a picture opens it to mark up what to change. */
function Picture({ box, draft, retry, remove }: { box: string; draft: Draft; retry: () => void; remove: () => void }) {
  const nav = useNavigation();
  const theme = useTheme();
  const isPicture = draft.mime.startsWith('image/');
  return (
    <View>
      {isPicture ? (
        <Pressable
          accessibilityRole="imagebutton"
          accessibilityLabel={`Mark up ${draft.name}`}
          disabled={!draft.attachment}
          onPress={() => draft.attachment && nav.navigate('Pictures', { ids: [draft.attachment.id], at: 0, box, pen: true })}
        >
          <Image source={{ uri: draft.preview }} style={[s.picture, !draft.attachment && s.going]} />
        </Pressable>
      ) : (
        <View style={[s.file, { backgroundColor: theme.raised }, !draft.attachment && s.going]} accessibilityLabel={draft.name}>
          <File size={18} color={theme.muted} />
          <Txt kind="sub" numberOfLines={1} ellipsizeMode="middle">
            {draft.name}
          </Txt>
          <Txt kind="sub" tone="muted">
            {bytesText(draft.size)}
          </Txt>
        </View>
      )}
      {!draft.attachment && (
        <View style={s.over} pointerEvents="box-none">
          {draft.error ? (
            <RoundButton label="Retry" icon={RotateCw} size={32} ground="#000000a6" ink="#ffffff" onPress={retry} />
          ) : (
            <ActivityIndicator />
          )}
        </View>
      )}
      <Pressable accessibilityRole="button" accessibilityLabel={`Remove ${draft.name}`} hitSlop={10} onPress={remove} style={s.remove}>
        <X size={14} color="#ffffff" />
      </Pressable>
    </View>
  );
}

const s = StyleSheet.create({
  bar: { borderTopWidth: StyleSheet.hairlineWidth, paddingHorizontal: 12, paddingVertical: 8, gap: 8 },
  flush: { borderTopWidth: 0, paddingHorizontal: 0, paddingVertical: 0 },
  line: { flexDirection: 'row', alignItems: 'flex-end', gap: 8 },
  answer: { marginLeft: 'auto' },
  shell: { flex: 1, borderWidth: 1, borderRadius: 20, paddingLeft: 14, paddingRight: 4, paddingBottom: 4, minHeight: 40 },
  typing: { flexDirection: 'row', alignItems: 'flex-end', gap: 6 },
  input: { flex: 1, maxHeight: 140, paddingTop: 9, paddingBottom: 9, fontSize: 17, lineHeight: 21 },
  /** Two lines before it grows. */
  wide: { minHeight: 62 },
  box: {
    maxHeight: 140,
    borderWidth: 1,
    borderRadius: 20,
    paddingHorizontal: 14,
    paddingTop: 9,
    paddingBottom: 9,
    fontSize: 17,
    lineHeight: 21,
  },
  pictures: { gap: 10, paddingTop: 10, paddingRight: 8 },
  picture: { width: 64, height: 64, borderRadius: 10 },
  chip: { overflow: 'hidden', borderWidth: StyleSheet.hairlineWidth },
  count: {
    position: 'absolute',
    left: 4,
    bottom: 4,
    minWidth: 20,
    height: 20,
    borderRadius: 10,
    paddingHorizontal: 5,
    alignItems: 'center',
    justifyContent: 'center',
  },
  file: { width: 150, height: 64, borderRadius: 10, padding: 8, justifyContent: 'space-between' },
  going: { opacity: 0.5 },
  over: { ...StyleSheet.absoluteFill, alignItems: 'center', justifyContent: 'center' },
  remove: {
    position: 'absolute',
    top: -6,
    right: -6,
    width: 22,
    height: 22,
    borderRadius: 11,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: '#1f2126',
  },
});

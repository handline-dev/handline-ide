import { bytesText } from '@handline/app-core/shared';
import { ArrowUp, File, Plus, RotateCw, Square, X } from 'lucide-react-native';
import { useNavigation } from '@react-navigation/native';
import { useEffect, type ReactNode } from 'react';
import { ActivityIndicator, Image, Pressable, ScrollView, StyleSheet, TextInput, View } from 'react-native';
import Animated, { FadeIn, FadeOut, LinearTransition } from 'react-native-reanimated';
import { useDraft } from '@handline/app-data';
import { tellTooMany, usePictures } from '#src/chat/pictures.ts';
import { RoundButton } from '#src/ui/Button.tsx';
import { typedInk, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

interface Props {
  /** Whose unsent words and pictures it holds: an agent's key, or `task:<id>`. */
  box: string;
  placeholder: string;
  /** Words it opens with when it holds none. */
  initial?: string;
  onSend: (text: string, pictures: string[]) => void;
  /** Shows Stop in place of Send while nothing is written. */
  stop?: () => void;
  above?: ReactNode;
  /** In place of the round Send: a button with its word, on a row under the words. */
  sendAs?: (send: { press: () => void; disabled: boolean }) => ReactNode;
  autoFocus?: boolean;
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
    stop,
    above,
    sendAs,
    autoFocus = false,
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
  const empty = !text.trim() && !pictures.drafts.length;
  const disabled = (empty && !mayBeEmpty) || pictures.busy;
  const press = () => {
    if (pictures.over) return tellTooMany();
    onSend(text.trim(), pictures.ids);
    setText('');
    pictures.clear();
  };
  const add = withPictures && <RoundButton label="Add a picture" icon={Plus} size={36} onPress={() => nav.navigate('Attach', { box })} />;
  const strip = pictures.drafts.length > 0 && (
    <Animated.View entering={FadeIn} exiting={FadeOut}>
      <ScrollView horizontal keyboardShouldPersistTaps="always" contentContainerStyle={s.pictures}>
        {pictures.drafts.map((d) => (
          <Animated.View key={d.key} entering={FadeIn} exiting={FadeOut} layout={LinearTransition}>
            <Picture draft={d} retry={() => pictures.retry(d.key)} remove={() => pictures.remove(d.key)} />
          </Animated.View>
        ))}
      </ScrollView>
    </Animated.View>
  );
  const input = (
    <TextInput
      accessibilityLabel={placeholder}
      style={[s.input, { color: typedInk }]}
      value={text}
      onChangeText={setText}
      placeholder={placeholder}
      placeholderTextColor={theme.hint}
      multiline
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

type Draft = ReturnType<typeof usePictures>['drafts'][number];

function Picture({ draft, retry, remove }: { draft: Draft; retry: () => void; remove: () => void }) {
  const theme = useTheme();
  const isPicture = draft.mime.startsWith('image/');
  return (
    <View>
      {isPicture ? (
        <Image source={{ uri: draft.preview }} style={[s.picture, !draft.attachment && s.going]} accessibilityLabel={draft.name} />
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

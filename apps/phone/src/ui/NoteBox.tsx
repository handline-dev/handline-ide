import { X, type LucideIcon } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
import { renderRefs, toRefs, withImages } from '@handline/app-core/shared';
import { knownAttachments, useDirectory } from '@handline/app-data';
import { Composer } from '#src/chat/Composer.tsx';
import { Button, RoundButton } from '#src/ui/Button.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** What a box's words say in the daemon's form, with its pictures. */
export function useWords() {
  const dir = useDirectory();
  return (text: string, ids: string[]) => {
    const known = knownAttachments(ids);
    const pictures = ids.map((id) => ({ id, name: known.find((a) => a.id === id)?.name ?? '' }));
    return withImages(toRefs(dir, text), pictures);
  };
}

export function BoxHead({ icon, label, close }: { icon: ReactNode; label: string; close: () => void }) {
  return (
    <View style={s.head}>
      {icon}
      <Txt kind="sub" tone="muted" style={s.fill} numberOfLines={1}>
        {label}
      </Txt>
      <RoundButton label="Cancel" icon={X} size={28} onPress={close} />
    </View>
  );
}

interface Props {
  box: string;
  head: string;
  hint: string;
  /** The answer its button gives, words and icon. */
  label: string;
  icon: LucideIcon;
  /** The words of one that did not go (an Undo, a refusal): in the box again. */
  kept?: string;
  /** See Composer's onSend. */
  send: (words: string, letGo: () => void) => void | Promise<boolean>;
  close: () => void;
  mayBeEmpty?: boolean;
  withPictures?: boolean;
  /** Inside content that has its own margins. */
  flush?: boolean;
}

/** An answer with words, in place of its buttons. */
export function NoteBox({ box, head, hint, label, icon: Icon, kept, send, close, mayBeEmpty, withPictures, flush }: Props) {
  const dir = useDirectory();
  const theme = useTheme();
  const wordsOf = useWords();
  return (
    <Composer
      box={box}
      placeholder={hint}
      initial={kept && renderRefs(dir, kept)}
      above={<BoxHead icon={<Icon size={16} color={theme.muted} />} label={head} close={close} />}
      autoFocus
      mayBeEmpty={mayBeEmpty}
      withPictures={withPictures}
      flush={flush}
      onSend={(text, ids, letGo) => send(wordsOf(text, ids), letGo)}
      sendAs={({ press, disabled }) => (
        <Button label={label} icon={Icon} tone="primary" disabled={disabled} onPress={press} style={s.send} />
      )}
    />
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  head: { flexDirection: 'row', alignItems: 'center', gap: 8, paddingLeft: 4 },
  send: { height: 40, paddingHorizontal: 14 },
});

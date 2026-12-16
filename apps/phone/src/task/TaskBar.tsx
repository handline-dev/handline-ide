import { Check, MessageCircle, Play, Undo2, X } from 'lucide-react-native';
import { useEffect, useState, type ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
import { renderRefs, toRefs, withImages } from '@handline/app-core/shared';
import { foundersTurn, openAsks, SEND_BACK, turnReply } from '@handline/app-core/tasks';
import { knownAttachments, useDirectory, useDraft, useNameOf, useVerdictPress, useWrite, why } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { useBox } from '#src/chat/pictures.ts';
import { Composer } from '#src/chat/Composer.tsx';
import { unanswered } from '#src/keptAnswers.ts';
import { Button, RoundButton } from '#src/ui/Button.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { notice } from '#src/ui/toasts.ts';
import { Txt } from '#src/ui/Txt.tsx';

const uploads = (ids: string[]) => {
  const known = knownAttachments(ids);
  return ids.map((id) => ({ id, name: known.find((a) => a.id === id)?.name ?? '' }));
};

/** The answers of a task at the foot of its screen: Approve or Send back, Run for a draft, else the box that answers the person's turn or
 *  comments. `answered` runs at the press that answers it. */
export function TaskBar({ t, answered }: { t: TaskDetail; answered?: () => void }) {
  const me = useMe();
  const nameOf = useNameOf();
  const theme = useTheme();
  const [writing, setWriting] = useState<'comment' | 'back' | null>(null);
  const isReady = !!t.review?.ready;
  const draft = t.state === 'draft';
  const turn = foundersTurn(t, me) ? t.turns?.at(-1) : undefined;
  const close = () => setWriting(null);
  if (writing === 'back' && isReady) return <SendBackBox t={t} close={close} answered={answered} />;
  if (writing || !(isReady || draft)) {
    const placeholder = writing || !turn ? `Comment to ${nameOf(t.to)}` : `Your answer to ${nameOf(turn.by)}`;
    return (
      <CommentBox
        t={t}
        placeholder={placeholder}
        above={writing && <BoxHead icon={<MessageCircle size={16} color={theme.muted} />} label={placeholder} close={close} />}
        autoFocus={!!writing}
        sent={() => {
          close();
          if (!writing) answered?.();
        }}
      />
    );
  }
  return (
    <View style={s.bar}>
      <RoundButton label={`Comment to ${nameOf(t.to)}`} icon={MessageCircle} onPress={() => setWriting('comment')} />
      {isReady ? <Verdict t={t} back={() => setWriting('back')} answered={answered} /> : <Run t={t} answered={answered} />}
    </View>
  );
}

function BoxHead({ icon, label, close }: { icon: ReactNode; label: string; close: () => void }) {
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

const refusedPress = (e: unknown) => notice(why(e));

function Verdict({ t, back, answered }: { t: TaskDetail; back: () => void; answered?: () => void }) {
  const { approve } = useVerdictPress(t, { pressed: answered, refused: refusedPress });
  return (
    <>
      <Button label={SEND_BACK.label} icon={Undo2} onPress={back} style={s.fill} />
      <Button label="Approve" icon={Check} tone="primary" onPress={approve} style={s.fill} />
    </>
  );
}

function Run({ t, answered }: { t: TaskDetail; answered?: () => void }) {
  const queue = useWrite('task.queue');
  // A plan's drafts go together with it, as its one OK.
  const tasks = [t.id, ...t.subtasks.filter((x) => x.state === 'draft').map((x) => x.id)];
  return (
    <Button
      label="Run"
      icon={Play}
      tone="primary"
      busy={queue.isPending}
      onPress={() => queue.mutate({ tasks }, { onSuccess: answered })}
      style={s.fill}
    />
  );
}

function SendBackBox({ t, close, answered }: { t: TaskDetail; close: () => void; answered?: () => void }) {
  const dir = useDirectory();
  const nameOf = useNameOf();
  const theme = useTheme();
  const box = `back:${t.id}`;
  const keptIn = useBox(box);
  const [draft, setDraft] = useDraft(keptIn);
  const { keptNote, sendBack } = useVerdictPress(t, {
    pressed: () => {
      close();
      answered?.();
    },
    refused: refusedPress,
  });
  // The words of one that did not go (an Undo, a refusal) are in the box again.
  useEffect(() => {
    const words = keptNote();
    if (words && !draft) setDraft(renderRefs(dir, words));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const label = SEND_BACK.to(nameOf(t.to));
  const send = (text: string, ids: string[]) => {
    const pictures = uploads(ids);
    const words = withImages(toRefs(dir, text), pictures);
    sendBack(words);
  };
  return (
    <Composer
      box={box}
      placeholder={SEND_BACK.hint}
      above={<BoxHead icon={<Undo2 size={16} color={theme.muted} />} label={label} close={close} />}
      autoFocus
      onSend={send}
      sendAs={({ press, disabled }) => (
        <Button label={SEND_BACK.label} icon={Undo2} tone="primary" disabled={disabled} onPress={press} style={s.send} />
      )}
    />
  );
}

function CommentBox(p: { t: TaskDetail; placeholder: string; above: ReactNode; autoFocus: boolean; sent: () => void }) {
  const { t, placeholder, above, autoFocus, sent } = p;
  const me = useMe();
  const dir = useDirectory();
  const box = `task:${t.id}`;
  const keptIn = useBox(box);
  const [, setDraft] = useDraft(keptIn);
  const add = useWrite('task.comment.add', String(t.id));
  const read = useWrite('inbox.mark_read', String(t.id)); // goes after the comment
  const send = (text: string, ids: string[]) => {
    const asked = foundersTurn(t, me) && !t.review?.ready && turnReply(t)?.text.includes(`<@${me}>`);
    const answers = asked ? openAsks(t, me).map((r) => r.id) : [];
    const pictures = uploads(ids);
    const words = withImages(toRefs(dir, text), pictures);
    // Refused, the box gets its words back; one with no answer yet is kept and goes again.
    add.mutateAsync({ task: t.id, text: words }).catch((e: unknown) => {
      if (!unanswered(e)) setDraft((d) => d || text);
    });
    if (answers.length) read.mutate({ ids: answers });
    sent();
  };
  return <Composer box={box} placeholder={placeholder} above={above} autoFocus={autoFocus} onSend={send} />;
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  bar: { flexDirection: 'row', gap: 10, paddingHorizontal: 16, paddingVertical: 10 },
  head: { flexDirection: 'row', alignItems: 'center', gap: 8, paddingLeft: 4 },
  send: { height: 40, paddingHorizontal: 14 },
});

import { Check, MessageCircle, Play, Undo2 } from 'lucide-react-native';
import { useState, type ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
import { foundersTurn, openAsks, SEND_BACK, turnReply } from '@handline/app-core/tasks';
import { useDraft, useNameOf, usePendingVerdicts, useVerdictPress, useWrite, why } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { useBox } from '#src/chat/pictures.ts';
import { Composer } from '#src/chat/Composer.tsx';
import { unanswered } from '#src/keptAnswers.ts';
import { Button, RoundButton } from '#src/ui/Button.tsx';
import { BoxHead, NoteBox, useWords } from '#src/ui/NoteBox.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { notice } from '#src/ui/toasts.ts';

/** The answers of a task at the foot of its screen: Approve or Send back, Run for a draft, else the box that answers the person's turn or
 *  comments. */
export function TaskBar({ t }: { t: TaskDetail }) {
  const me = useMe();
  const nameOf = useNameOf();
  const theme = useTheme();
  const [writing, setWriting] = useState<'comment' | 'back' | 'approve' | null>(null);
  const isReady = !!t.review?.ready;
  const draft = t.state === 'draft';
  const turn = foundersTurn(t, me) ? t.turns?.at(-1) : undefined;
  const close = () => setWriting(null);
  if (writing === 'back' && isReady) return <SendBackBox t={t} close={close} />;
  if (writing === 'approve' && isReady) return <ApproveBox t={t} close={close} />;
  if (writing || !(isReady || draft)) {
    const placeholder = writing || !turn ? `Comment to ${nameOf(t.to)}` : `Your answer to ${nameOf(turn.by)}`;
    return (
      <CommentBox
        t={t}
        placeholder={placeholder}
        above={writing && <BoxHead icon={<MessageCircle size={16} color={theme.muted} />} label={placeholder} close={close} />}
        autoFocus={!!writing}
        sent={close}
      />
    );
  }
  return (
    <View style={s.bar}>
      <RoundButton label={`Comment to ${nameOf(t.to)}`} icon={MessageCircle} onPress={() => setWriting('comment')} />
      {isReady ? <Verdict t={t} write={setWriting} /> : <Run t={t} />}
    </View>
  );
}

const refusedPress = (e: unknown) => notice(why(e));

function Verdict({ t, write }: { t: TaskDetail; write: (answer: 'back' | 'approve') => void }) {
  const { approve } = useVerdictPress(t, { refused: refusedPress });
  const given = usePendingVerdicts().has(t.id); // a second answer meanwhile is none, and its words would be lost
  return (
    <>
      <Button label={SEND_BACK.label} icon={Undo2} onPress={() => write('back')} style={s.fill} />
      <Button
        label="Approve"
        icon={Check}
        tone="primary"
        onPress={approve}
        onHold={given ? undefined : () => write('approve')}
        style={s.fill}
      />
    </>
  );
}

function Run({ t }: { t: TaskDetail }) {
  const queue = useWrite('task.queue');
  // A plan's drafts go together with it, as its one OK.
  const tasks = [t.id, ...t.subtasks.filter((x) => x.state === 'draft').map((x) => x.id)];
  return <Button label="Run" icon={Play} tone="primary" busy={queue.isPending} onPress={() => queue.mutate({ tasks })} style={s.fill} />;
}

function SendBackBox({ t, close }: { t: TaskDetail; close: () => void }) {
  const nameOf = useNameOf();
  const { keptNote, sendBack } = useVerdictPress(t, { pressed: close, refused: refusedPress });
  return (
    <NoteBox
      box={`back:${t.id}`}
      head={SEND_BACK.to(nameOf(t.to))}
      hint={SEND_BACK.hint}
      label={SEND_BACK.label}
      icon={Undo2}
      kept={keptNote('back')}
      send={sendBack}
      close={close}
    />
  );
}

function ApproveBox({ t, close }: { t: TaskDetail; close: () => void }) {
  const { keptNote, approveWith } = useVerdictPress(t, { pressed: close, refused: refusedPress });
  return (
    <NoteBox
      box={`approve:${t.id}`}
      head="Approve with a note"
      hint="Anything to add"
      label="Approve"
      icon={Check}
      kept={keptNote('approve')}
      send={approveWith}
      close={close}
      mayBeEmpty
    />
  );
}

function CommentBox(p: { t: TaskDetail; placeholder: string; above: ReactNode; autoFocus: boolean; sent: () => void }) {
  const { t, placeholder, above, autoFocus, sent } = p;
  const me = useMe();
  const wordsOf = useWords();
  const box = `task:${t.id}`;
  const keptIn = useBox(box);
  const [, setDraft] = useDraft(keptIn);
  const add = useWrite('task.comment.add', String(t.id));
  const read = useWrite('inbox.mark_read', String(t.id)); // goes after the comment
  const send = (text: string, ids: string[]) => {
    const asked = foundersTurn(t, me) && !t.review?.ready && turnReply(t)?.text.includes(`<@${me}>`);
    const answers = asked ? openAsks(t, me).map((r) => r.id) : [];
    const words = wordsOf(text, ids);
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
});

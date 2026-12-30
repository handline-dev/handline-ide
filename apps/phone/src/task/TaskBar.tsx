import { useNavigation } from '@react-navigation/native';
import { Check, MessageCircle, Play, Undo2 } from 'lucide-react-native';
import { useState, type ReactNode } from 'react';
import { Alert, Keyboard, StyleSheet, View } from 'react-native';
import { foundersTurn, isChanging, openAsks, SEND_BACK, startsAfter, turnReply } from '@handline/app-core/tasks';
import { useDraft, useNameOf, usePendingVerdicts, useSettledVerdict, useVerdictPress, useWrite, why } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { Composer } from '#src/chat/Composer.tsx';
import { usePictures } from '#src/chat/pictures.ts';
import { useMarked, useNotesAdded } from '#src/marks/held.ts';
import { SettledBar } from '#src/requests/SettledBar.tsx';
import { unanswered } from '#src/keptAnswers.ts';
import { AssignLine, MentionList, useReach } from '#src/task/CommentAssign.tsx';
import { setAssignTo, useAssignTo } from '#src/task/assignTo.ts';
import { useStoryDrafts } from '#src/task/RunPlanScreen.tsx';
import { Button, RoundButton } from '#src/ui/Button.tsx';
import { BoxHead, NoteBox, useWords } from '#src/ui/NoteBox.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { notice } from '#src/ui/toasts.ts';

/** The one draft of a task's comment, Send back and Approve with a note: its words, its pictures and the notes on them stay in whichever
 *  is opened. Pictures marked on the screen go here too (Task.tsx). */
export const taskBox = (task: number) => `task:${task}`;

/** The answers of a task at the foot of its screen: Approve or Send back, Run for a draft, else the box that answers the person's turn or
 *  comments. */
export function TaskBar({ t }: { t: TaskDetail }) {
  const me = useMe();
  const nameOf = useNameOf();
  const theme = useTheme();
  const [writing, setWriting] = useState<'comment' | 'back' | 'approve' | null>(null);
  // Answered, the box takes the place of the buttons at once; an Undo brings them back.
  const answered = usePendingVerdicts().has(t.id);
  const isReady = !!t.review?.ready && !answered;
  const storyDrafts = t.subtasks.some((x) => x.state === 'draft');
  const draft = t.state === 'draft' || storyDrafts;
  const turn = !answered && foundersTurn(t, me) ? t.turns?.at(-1) : undefined;
  const close = () => setWriting(null);
  // Notes just added to a picture show at once, in the comment box where only the buttons are.
  const added = useNotesAdded(taskBox(t.id));
  const [seen, setSeen] = useState(added);
  if (added !== seen) {
    setSeen(added);
    if (!writing && (isReady || draft)) setWriting('comment');
  }
  // Its end already held elsewhere: said where the buttons were.
  const settled = useSettledVerdict(t.id);
  if (settled) return <SettledBar settled={settled} />;
  if (writing === 'back' && isReady) return <SendBackBox t={t} close={close} />;
  if (writing === 'approve' && isReady) return <ApproveBox t={t} close={close} />;
  if (writing || !(isReady || draft)) {
    const placeholder = (writing && !storyDrafts) || !turn ? `Comment to ${nameOf(t.to)}` : `Your answer to ${nameOf(turn.by)}`;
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
      {isReady ? <Verdict t={t} write={setWriting} /> : storyDrafts ? <RunStory t={t} /> : <Run t={t} />}
    </View>
  );
}

const refusedPress = (e: unknown) => notice(why(e));

function Verdict({ t, write }: { t: TaskDetail; write: (answer: 'back' | 'approve') => void }) {
  const { approve } = useVerdictPress(t, { refused: refusedPress });
  const [typed] = useDraft(taskBox(t.id));
  const pictures = usePictures(taskBox(t.id));
  const marked = useMarked(taskBox(t.id));
  // What is written already is shown before it goes with the Approve, never left behind.
  const written = !!typed.trim() || pictures.drafts.length > 0 || marked.length > 0;
  return (
    <>
      <Button label={SEND_BACK.label} icon={Undo2} onPress={() => write('back')} style={s.fill} />
      <Button
        label="Approve"
        icon={Check}
        tone="primary"
        onPress={written ? () => write('approve') : approve}
        onHold={() => write('approve')}
        style={s.fill}
      />
    </>
  );
}

function Run({ t }: { t: TaskDetail }) {
  const queue = useWrite('task.queue');
  return (
    <Button label="Run" icon={Play} tone="primary" busy={queue.isPending} onPress={() => queue.mutate({ tasks: [t.id] })} style={s.fill} />
  );
}

/** A story's drafts: one that waits on nothing starts at once, else the window shows the order first. */
function RunStory({ t }: { t: TaskDetail }) {
  const queue = useWrite('task.queue');
  const navigation = useNavigation();
  const { ready, drafts, open } = useStoryDrafts(t);
  const [only] = drafts;
  const press = () => {
    if (t.state !== 'draft' && drafts.length === 1 && !isChanging(only) && !startsAfter(only, open).length)
      queue.mutate({ tasks: [only.id] }, { onError: refusedPress });
    else navigation.navigate('RunPlan', { task: t.id });
  };
  const n = drafts.filter((d) => !isChanging(d)).length;
  return (
    <Button
      label={n ? `Run ${n}` : 'Run'}
      icon={Play}
      tone="primary"
      busy={queue.isPending}
      disabled={!ready || !drafts.length}
      onPress={press}
      style={s.fill}
    />
  );
}

type Outcome = { going: () => void; then: () => void; undone: (e?: unknown) => void };
/** Whether an answer went, for its box: not after an Undo or a refusal. One with no answer yet is kept and goes again, so it counts as gone. */
const outcome = (letGo: () => void, press: (on: Outcome) => void) =>
  new Promise<boolean>((went) => press({ going: letGo, then: () => went(true), undone: (e) => went(e !== undefined && unanswered(e)) }));

function SendBackBox({ t, close }: { t: TaskDetail; close: () => void }) {
  const nameOf = useNameOf();
  const { sendBack } = useVerdictPress(t, { pressed: close, refused: refusedPress });
  const send = (words: string, letGo: () => void) => {
    if (words) return outcome(letGo, (on) => sendBack(words, on));
    Alert.alert('Send back without a note?', undefined, [
      { text: 'Cancel', style: 'cancel' },
      { text: SEND_BACK.label, onPress: () => sendBack('') },
    ]);
  };
  return (
    <NoteBox
      box={taskBox(t.id)}
      head={SEND_BACK.to(nameOf(t.to))}
      hint={SEND_BACK.hint}
      label={SEND_BACK.label}
      icon={Undo2}
      send={send}
      close={close}
      mayBeEmpty
    />
  );
}

function ApproveBox({ t, close }: { t: TaskDetail; close: () => void }) {
  const { approveWith } = useVerdictPress(t, { pressed: close, refused: refusedPress });
  return (
    <NoteBox
      box={taskBox(t.id)}
      head="Approve with a note"
      hint="Anything to add"
      label="Approve"
      icon={Check}
      send={(words, letGo) => outcome(letGo, ({ then, ...on }) => approveWith(words, { ...on, sent: then }))}
      close={close}
      mayBeEmpty
    />
  );
}

function CommentBox(p: { t: TaskDetail; placeholder: string; above: ReactNode; autoFocus: boolean; sent: () => void }) {
  const { t, placeholder, above, autoFocus, sent } = p;
  const me = useMe();
  const wordsOf = useWords();
  const box = taskBox(t.id);
  const [typed, setDraft] = useDraft(box);
  const to = useAssignTo(t.id);
  const nameOf = useNameOf();
  const reach = useReach(t, typed, to);
  const add = useWrite('task.comment.add', String(t.id));
  const read = useWrite('inbox.mark_read', String(t.id)); // goes after the comment
  const send = (text: string, ids: string[]) => {
    const asked = foundersTurn(t, me) && !t.review?.ready && turnReply(t)?.text.includes(`<@${me}>`);
    const answers = asked ? openAsks(t, me).map((r) => r.id) : [];
    const words = wordsOf(text, ids);
    // Refused, the box gets its words back; one with no answer yet is kept and goes again.
    const handed = to;
    setAssignTo(t.id, null);
    add.mutateAsync({ task: t.id, text: words, ...(handed ? { owner: handed } : {}) }).catch((e: unknown) => {
      if (!unanswered(e)) {
        setDraft((d) => d || text);
        if (handed) setAssignTo(t.id, handed);
      }
    });
    if (answers.length) read.mutate({ ids: answers });
    Keyboard.dismiss(); // the thread shows the new line, not the keyboard
    sent();
  };
  const lines = (
    <>
      <MentionList t={t} text={typed} setText={setDraft} />
      {above}
      <AssignLine t={t} to={to} reach={reach} />
    </>
  );
  const hint = to ? `Comment and assign to ${nameOf(to)}` : placeholder;
  return <Composer box={box} placeholder={hint} above={lines} autoFocus={autoFocus} onSend={send} />;
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  bar: { flexDirection: 'row', gap: 10, paddingHorizontal: 16, paddingVertical: 10 },
});

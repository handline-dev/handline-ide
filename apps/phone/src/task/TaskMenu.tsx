// The task screen's ··· button: the verbs its state allows, in one flat list like the Mac's More menu.
import { useNavigation } from '@react-navigation/native';
import { Ellipsis } from 'lucide-react-native';
import { Alert } from 'react-native';
import type { MenuAction } from '@expo/ui/community/menu';
import { useDiscardQuestion, why, useWrite } from '@handline/app-data';
import type { TaskDetail } from '@handline/client';
import { laterActions, useTaskLater } from '#src/requests/later.ts';
import { MenuButton } from '#src/ui/MenuButton.tsx';
import { notice } from '#src/ui/toasts.ts';

/** Whether the task's state allows any verb: a discarded task has none. */
export const hasMenu = (t: TaskDetail) => t.state !== 'discarded';

export function TaskMenu({ t }: { t: TaskDetail }) {
  const nav = useNavigation();
  const later = useTaskLater(t.id);
  const done = useWrite('task.done');
  const reopen = useWrite('task.reopen');
  const discard = useWrite('task.discard');
  const askDiscard = useDiscardQuestion();
  const draft = useWrite('task.draft');
  const ended = t.state === 'done' || t.state === 'discarded';
  const open = !ended;
  const refused = { onError: (e: unknown) => notice(why(e)) };
  /** Open work that serves a request goes with it, so the person is asked first. */
  const discardAsked = async () => {
    const question = t.request === t.id ? await askDiscard([t.id]) : null;
    if (!question) return discard.mutate({ task: t.id }, refused);
    Alert.alert(question.title, question.line || undefined, [
      { text: 'Cancel', style: 'cancel' },
      { text: 'Discard', style: 'destructive', onPress: () => discard.mutate({ task: t.id, confirm_request_work: true }, refused) },
    ]);
  };
  const actions: MenuAction[] = [
    ...(open ? [{ id: 'assign', title: 'Assign…', image: 'person' as const }] : []),
    ...(later && open ? [{ id: 'later', title: 'Later', image: 'clock' as const, subactions: laterActions(later.off) }] : []),
    ...(open ? [{ id: 'done', title: 'Done', image: 'checkmark' as const }] : []),
    ...(t.state === 'done' ? [{ id: 'reopen', title: 'Reopen', image: 'arrow.uturn.backward' as const }] : []),
    ...(t.state === 'queued' ? [{ id: 'draft', title: 'Back to draft', image: 'square.and.pencil' as const }] : []),
    ...(open ? [{ id: 'discard', title: 'Discard', image: 'trash' as const, attributes: { destructive: true } }] : []),
  ];
  const pick = (id: string) => {
    if (id.startsWith('later:')) return later?.put(id.slice('later:'.length));
    if (id === 'assign') return nav.navigate('AssignTo', { task: t.id, now: true });
    if (id === 'done') return done.mutate({ task: t.id }, refused);
    if (id === 'reopen') return reopen.mutate({ task: t.id }, refused);
    if (id === 'draft') return draft.mutate({ tasks: [t.id] }, refused);
    if (id === 'discard') return void discardAsked().catch(refused.onError);
  };
  return <MenuButton label="More" icon={Ellipsis} actions={actions} onPick={pick} />;
}

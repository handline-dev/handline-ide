// One thing that waits on the person, whole, with its answers; once answered, the next one slides in.
import { StackActions, useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { useLayoutEffect, useState, type ReactNode } from 'react';
import { ScrollView, StyleSheet } from 'react-native';
import { turnKey } from '@handline/app-core/requests';
import { agoOrDate } from '@handline/app-core/shared';
import { useAgentDetail, useDirectory, useNameOf, usePromptAnswer, useRequests, useTask, useTaskSeen } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { Prompt, RequestsViewRow } from '@handline/client';
import { firstWorktrees, ProposalAsk, ProposalBar } from '#src/requests/ProposalAsk.tsx';
import { PromptAsk, PromptBar } from '#src/requests/PromptAsk.tsx';
import { Ask } from '#src/task/Ask.tsx';
import { TaskBar } from '#src/task/TaskBar.tsx';
import { HeaderAgent } from '#src/ui/HeaderAgent.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { SIDE } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function Item({ route }: StaticScreenProps<{ row: string }>) {
  const { turn, loaded, failed, retry } = useRequests();
  const at = turn.findIndex((p) => turnKey(p) === route.params.row);
  // Answered, here or on the computer, its row leaves the list: the screen keeps what it showed while it goes.
  const [kept, setKept] = useState<RequestsViewRow | null>(at < 0 ? null : turn[at]);
  if (at >= 0 && turn[at] !== kept) setKept(turn[at]);
  const nav = useNavigation();
  const gone = at < 0;
  useHeader(kept, gone ? '' : `${at + 1} / ${turn.length}`);
  const answered = () => {
    const next = turn[at + 1] ?? turn.find((_, i) => i !== at);
    nav.dispatch(next ? StackActions.replace('Item', { row: turnKey(next) }) : StackActions.popToTop());
  };
  if (!kept) return <Screen>{loaded ? <Already /> : <Waiting failed={failed} retry={() => void retry()} />}</Screen>;
  const end = { answered, gone };
  if (kept.source === 'proposal') return <ProposalItem p={kept} {...end} />;
  if (kept.source === 'prompt' && kept.agent) return <PromptItem agent={kept.agent} id={kept.id ?? null} {...end} />;
  if (kept.task !== null) return <TaskItem task={kept.task} asked={kept.ask ?? null} {...end} />;
  return (
    <Whole>
      <Txt kind="title">{kept.title}</Txt>
      {kept.ask && <Txt>{kept.ask}</Txt>}
    </Whole>
  );
}

const Already = () => (
  <Txt tone="muted" style={s.none}>
    Already answered
  </Txt>
);

function useHeader(p: RequestsViewRow | null, place: string) {
  const nav = useNavigation();
  const now = useNow();
  const dir = useDirectory();
  const who = p?.proposal?.requested_by ?? p?.agent ?? null;
  const team = dir.workspaces.find((w) => w.key === p?.workspace)?.name;
  const line = p ? [team, agoOrDate(p.last_at, now)].filter(Boolean).join(' · ') : '';
  useLayoutEffect(() => {
    nav.setOptions({
      headerTitle: () => <HeaderAgent who={who} line={line} />,
      headerRightBackgroundVisible: false,
      headerRight: place
        ? () => (
            <Txt kind="sub" tone="muted" style={s.place}>
              {place}
            </Txt>
          )
        : undefined,
    }); // the options of the stack's screen, which the app's list of screens does not type
  }, [nav, who, line, place]);
}

interface End {
  /** Runs at the press that answers it. */
  answered: () => void;
  /** It waits no more: its answers go. */
  gone: boolean;
}

function Whole({ children, bar }: { children: ReactNode; bar?: ReactNode }) {
  return (
    <Screen bar={bar}>
      <ScrollView contentContainerStyle={s.body} keyboardDismissMode="on-drag" keyboardShouldPersistTaps="handled">
        {children}
      </ScrollView>
    </Screen>
  );
}

function TaskItem({ task, asked, answered, gone }: End & { task: number; asked: string | null }) {
  const read = useTask(task);
  useTaskSeen(task);
  const t = read.data;
  if (!t) return <Screen>{<Waiting failed={read.isError} retry={() => void read.refetch()} />}</Screen>;
  return (
    <Whole bar={!gone && <TaskBar t={t} answered={answered} />}>
      <Ask t={t} asked={asked} />
    </Whole>
  );
}

function ProposalItem({ p, answered, gone }: End & { p: RequestsViewRow }) {
  const [picked, setPicked] = useState(() => firstWorktrees(p.proposal ?? undefined));
  if (!p.proposal) return null;
  return (
    <Whole bar={!gone && <ProposalBar id={p.proposal.id} worktrees={picked} answered={answered} />}>
      <ProposalAsk p={p.proposal} worktrees={picked} pick={setPicked} />
    </Whole>
  );
}

/** `id`: the prompt the row is about; another one the agent stands on since is a row of its own. */
function PromptItem({ agent, id, ...end }: End & { agent: string; id: string | null }) {
  const read = useAgentDetail(agent);
  const now = read.data?.prompt;
  const prompt = now?.id === id ? now : undefined;
  const [kept, setKept] = useState(prompt ?? null);
  if (prompt && prompt !== kept) setKept(prompt);
  if (!kept) return <Screen>{read.data ? <Already /> : <Waiting failed={read.isError} retry={() => void read.refetch()} />}</Screen>;
  return <PromptWhole agent={agent} p={kept} {...end} gone={end.gone || !prompt} />;
}

function PromptWhole({ agent, p, answered, gone }: End & { agent: string; p: Prompt }) {
  const a = usePromptAnswer(agent, p);
  const name = useNameOf()(agent);
  return (
    <Whole bar={!gone && <PromptBar p={p} a={a} name={name} answered={answered} />}>
      <PromptAsk p={p} a={a} answered={answered} />
    </Whole>
  );
}

const s = StyleSheet.create({
  body: { paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 32, gap: 14 },
  none: { textAlign: 'center', paddingVertical: 64 },
  place: { fontVariant: ['tabular-nums'] },
});

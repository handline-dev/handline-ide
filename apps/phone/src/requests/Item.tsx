// One thing that waits on the person, whole, with its answers; once answered, it stays and says how it ended.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Check, Minus, RotateCw, Undo2, X, type LucideIcon } from 'lucide-react-native';
import { useLayoutEffect, useState, type ReactNode } from 'react';
import { ScrollView, StyleSheet } from 'react-native';
import { secretVerb, turnKey } from '@handline/app-core/requests';
import { agoOrDate, isPerson, previewText, runOutcome, type RunOutcome } from '@handline/app-core/shared';
import { foundersTurn, verdictOf, verdictWord } from '@handline/app-core/tasks';
import {
  answerSaid,
  useAgentDetail,
  useDirectory,
  useNameOf,
  usePendingVerdicts,
  usePromptAnswer,
  usePromptAnswered,
  useProposals,
  useProposalWords,
  useRequests,
  useTask,
  useTaskSeen,
  type Choice,
} from '@handline/app-data';
import { useMe, useNow } from '@handline/app-react';
import type { Prompt, Proposal, RequestsViewRow, TaskDetail } from '@handline/client';
import { EndedBar, GoneBar } from '#src/requests/EndedBar.tsx';
import { firstWorktrees, ProposalAsk, ProposalBar } from '#src/requests/ProposalAsk.tsx';
import { PromptAsk, PromptBar } from '#src/requests/PromptAsk.tsx';
import { useSecretAsk } from '#src/requests/SecretAsk.tsx';
import { Ask } from '#src/task/Ask.tsx';
import { TaskBar } from '#src/task/TaskBar.tsx';
import { HeaderAgent } from '#src/ui/HeaderAgent.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { SIDE } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** A notice can open another request over this one: each row is a screen of its own. */
export const Item = ({ route }: StaticScreenProps<{ row: string }>) => <Row key={route.params.row} row={route.params.row} />;

function Row({ row }: { row: string }) {
  const { turn, later, loaded, failed, retry } = useRequests();
  // Answered, here or on the computer, its row leaves the list: the screen keeps what it showed.
  const [kept, setKept] = useState<RequestsViewRow | null>(null);
  // A task has one row, whose key changes with what it asks.
  const same = (p: RequestsViewRow) => turnKey(p) === row || (kept !== null && kept.task !== null && p.task === kept.task);
  const at = turn.findIndex(same);
  if (at >= 0 && turn[at] !== kept) setKept(turn[at]);
  const gone = at < 0 && !later.some((l) => same(l.p));
  useHeader(kept, at < 0 ? '' : `${at + 1} / ${turn.length}`);
  if (!kept) return <Screen>{loaded ? <Already /> : <Waiting failed={failed} retry={() => void retry()} />}</Screen>;
  if (kept.source === 'proposal' && kept.proposal?.kind === 'secret') return <SecretItem p={kept.proposal} gone={gone} />;
  if (kept.source === 'proposal') return <ProposalItem p={kept} gone={gone} />;
  if (kept.source === 'prompt' && kept.agent) return <PromptItem agent={kept.agent} id={kept.id ?? null} gone={gone} />;
  if (kept.task !== null) return <TaskItem task={kept.task} row={kept} gone={gone} />;
  return (
    <Whole bar={gone && <GoneBar />}>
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

function Whole({ children, bar }: { children: ReactNode; bar?: ReactNode }) {
  return (
    <Screen bar={bar}>
      <ScrollView contentContainerStyle={s.body} keyboardDismissMode="on-drag" keyboardShouldPersistTaps="handled">
        {children}
      </ScrollView>
    </Screen>
  );
}

/** It waits on an answer of the person's, as the task itself says. */
const waits = (t: TaskDetail, me: string) => !!t.review?.ready || foundersTurn(t, me);

/** `gone`, here and below: it waits no more, and how it ended takes the place of its answers. */
function TaskItem({ task, row, gone }: { task: number; row: RequestsViewRow; gone: boolean }) {
  const me = useMe();
  const read = useTask(task);
  useTaskSeen(task);
  const t = read.data;
  // What was asked is gone from the task once it is answered: it stays on the screen as it was.
  const [asked, setAsked] = useState(t);
  const over = gone || (!!t && !!asked && waits(asked, me) && !waits(t, me));
  if (t && t !== asked && (!asked || !over)) setAsked(t);
  if (!t) return <Screen>{<Waiting failed={read.isError} retry={() => void read.refetch()} />}</Screen>;
  return (
    <Whole bar={over ? <TaskEnded t={t} since={row.last_at} verdict={!!asked?.review?.ready} /> : <TaskBar t={t} />}>
      <Ask t={asked ?? t} asked={row.ask ?? null} />
    </Whole>
  );
}

/** The person's verdict on a result (`verdict`: one was asked; the task keeps an older one too), else what they wrote since it was asked. */
function TaskEnded({ t, since, verdict }: { t: TaskDetail; since: string; verdict: boolean }) {
  const me = useMe();
  const dir = useDirectory();
  const pending = usePendingVerdicts().get(t.id);
  const given = pending ?? (verdict ? verdictOf(t) : null);
  if (given) return <EndedBar icon={given.ok ? Check : Undo2} said={verdictWord(given.ok)} />;
  const mine = t.comments.findLast((c) => isPerson(c.author, me) && Date.parse(c.at) >= Date.parse(since));
  return mine ? <EndedBar icon={Check} said={`You answered ${previewText(dir, mine.text)}`} /> : <GoneBar />;
}

const PROPOSAL_ICON: Record<RunOutcome['mark'], LucideIcon> = { ok: Check, fail: X, denied: X, running: RotateCw, other: Minus };

function ProposalItem({ p, gone }: { p: RequestsViewRow; gone: boolean }) {
  const [picked, setPicked] = useState(() => firstWorktrees(p.proposal ?? undefined));
  const listed = useProposals().data?.proposals.find((x) => x.id === p.proposal?.id);
  if (!p.proposal) return null;
  const end = listed && runOutcome(listed);
  // While it waits it is as the daemon has it now; once answered it stays as it was asked.
  const shown = listed?.state === 'open' ? listed : p.proposal;
  let bar: ReactNode = <ProposalBar id={shown.id} worktrees={picked} place={shown.hang?.place} />;
  if (end) bar = <EndedBar icon={PROPOSAL_ICON[end.mark]} said={end.word} />;
  else if (gone && !listed) bar = <GoneBar />;
  return (
    <Whole bar={bar}>
      <ProposalAsk p={shown} worktrees={picked} pick={end ? undefined : setPicked} />
    </Whole>
  );
}

/** A secret ask: its fields and Save while it waits, then how it ended. */
function SecretItem({ p, gone }: { p: Proposal; gone: boolean }) {
  const words = useProposalWords();
  const listed = useProposals().data?.proposals.find((x) => x.id === p.id) ?? p;
  const end = listed.state === 'open' ? null : runOutcome(listed);
  const { body, bar } = useSecretAsk(listed, words.title(listed), !end && !gone);
  const done = listed.secret && secretVerb(listed.secret) === 'delete' ? 'Deleted' : 'Saved';
  const ended = end ? <EndedBar icon={PROPOSAL_ICON[end.mark]} said={end.mark === 'ok' ? done : end.word} /> : gone && <GoneBar />;
  return <Whole bar={bar ?? ended}>{body}</Whole>;
}

/** `id`: the prompt the row is about; another one the agent stands on since is a row of its own. */
function PromptItem({ agent, id, gone }: { agent: string; id: string | null; gone: boolean }) {
  const read = useAgentDetail(agent);
  const now = read.data?.prompt;
  const prompt = now?.id === id ? now : undefined;
  const [kept, setKept] = useState(prompt ?? null);
  if (prompt && prompt !== kept) setKept(prompt);
  if (!kept) return <Screen>{read.data ? <Already /> : <Waiting failed={read.isError} retry={() => void read.refetch()} />}</Screen>;
  return <PromptWhole agent={agent} p={kept} gone={gone || !prompt} />;
}

function PromptWhole({ agent, p, gone }: { agent: string; p: Prompt; gone: boolean }) {
  const a = usePromptAnswer(agent, p);
  const given = usePromptAnswered(agent, p.id);
  // Its answer shows from the press; a refused one is none, and the buttons are back.
  const ended = gone || given !== undefined;
  const name = useNameOf()(agent);
  const nav = useNavigation();
  return (
    <Whole bar={ended ? <PromptEnded p={p} given={given} /> : <PromptBar p={p} a={a} name={name} />}>
      <PromptAsk p={p} a={a} ended={ended ? { given } : undefined} chat={{ name, open: () => nav.navigate('Chat', { agent }) }} />
    </Whole>
  );
}

function PromptEnded({ p, given }: { p: Prompt; given: Choice | undefined }) {
  if (given === undefined) return <GoneBar />;
  const { yes, text } = answerSaid(p, given);
  return <EndedBar icon={yes === false ? X : Check} said={text} />;
}

const s = StyleSheet.create({
  body: { paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 32, gap: 14 },
  none: { textAlign: 'center', paddingVertical: 64 },
  place: { fontVariant: ['tabular-nums'] },
});

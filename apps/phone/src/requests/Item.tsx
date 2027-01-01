// One thing that waits on the person and is no task, whole, with its answers; once answered, it stays and says how it ended.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Check, X } from 'lucide-react-native';
import { useLayoutEffect, useState, type ReactNode } from 'react';
import { ScrollView, StyleSheet } from 'react-native';
import { secretVerb, turnKey } from '@handline/app-core/requests';
import { agoOrDate, runOutcome } from '@handline/app-core/shared';
import {
  answerSaid,
  useAgentDetail,
  useDirectory,
  useNameOf,
  usePromptAnswer,
  usePromptAnswered,
  usePromptSettled,
  useProposalNote,
  useProposals,
  useProposalWords,
  useRequests,
  type Choice,
  type Settled,
} from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { Prompt, Proposal, RequestsViewRow } from '@handline/client';
import { EndedBar, GoneBar, PROPOSAL_ICON } from '#src/requests/EndedBar.tsx';
import { MAC_ROW, MacItem } from '#src/requests/MacAsk.tsx';
import { ShareItem } from '#src/requests/ShareAsk.tsx';
import { SHARE_ROW } from '#src/requests/shareAsks.ts';
import { SettledBar } from '#src/requests/SettledBar.tsx';
import { firstWorktrees, ProposalAsk, ProposalBar } from '#src/requests/ProposalAsk.tsx';
import { PromptAsk, PromptBar } from '#src/requests/PromptAsk.tsx';
import { useSecretAsk } from '#src/requests/SecretAsk.tsx';
import { ItemShape, requestLayout } from '#src/requests/Shapes.tsx';
import { HeaderAgent } from '#src/ui/HeaderAgent.tsx';
import { Screen, Waiting } from '#src/ui/Screen.tsx';
import { Txt } from '#src/ui/Txt.tsx';

const proposalKey = (p: Proposal) => `turn:proposal:${p.id}`;

/** A notice can open another request over this one: each row is a screen of its own. */
export const Item = ({ route }: StaticScreenProps<{ row: string }>) => {
  const { row } = route.params;
  if (row.startsWith(SHARE_ROW)) return <ShareItem key={row} device={row.slice(SHARE_ROW.length)} />;
  return row.startsWith(MAC_ROW) ? <MacItem key={row} row={row} /> : <RequestItem key={row} row={row} />;
};

export function RequestItem({ row }: { row: string }) {
  const { turn, later, decided, loaded, failed, retry } = useRequests();
  // Answered, here or on the computer, its row leaves the list: the screen keeps what it showed.
  const [kept, setKept] = useState<RequestsViewRow | null>(null);
  const same = (p: RequestsViewRow) => turnKey(p) === row;
  const at = turn.find(same);
  if (at && at !== kept) setKept(at);
  const gone = loaded && !at && !later.some((l) => same(l.p));
  const settled = decided.find((d) => d.proposal && proposalKey(d.proposal) === row)?.proposal;
  const listed = useProposals().data?.proposals.find((x) => proposalKey(x) === row);
  const proposal = kept?.proposal ?? settled ?? listed;
  useHeader(kept, proposal);
  if (proposal && (!kept || kept.source === 'proposal')) {
    const End = proposal.kind === 'secret' ? SecretItem : ProposalItem;
    return <End p={proposal} listed={listed ?? settled ?? undefined} gone={gone} />;
  }
  if (!kept) return <Screen>{loaded ? <Already /> : <ItemWaiting row={row} failed={failed} retry={retry} />}</Screen>;
  if (kept.source === 'prompt' && kept.agent) return <PromptItem agent={kept.agent} id={kept.id ?? null} gone={gone} />;
  return (
    <Whole bar={gone && <GoneBar />}>
      <Txt kind="title">{kept.title}</Txt>
      {kept.ask && <Txt>{kept.ask}</Txt>}
    </Whole>
  );
}

const ItemWaiting = ({ row, failed, retry }: { row?: string; failed: boolean; retry: () => unknown }) => (
  <Waiting failed={failed} retry={() => void retry()}>
    <ItemShape proposal={!!row?.startsWith('turn:proposal')} />
  </Waiting>
);

const Already = () => (
  <Txt tone="muted" style={s.none}>
    Already answered
  </Txt>
);

function useHeader(p: RequestsViewRow | null, proposal: Proposal | undefined) {
  const nav = useNavigation();
  const now = useNow();
  const dir = useDirectory();
  const who = proposal?.requested_by ?? proposal?.agent ?? p?.agent ?? null;
  const at = p?.last_at ?? proposal?.settled ?? proposal?.created;
  const home = p?.workspace ?? dir.agents.find((a) => a.key === who)?.workspace;
  const team = dir.workspaces.find((w) => w.key === home)?.name;
  const line = at ? [team, agoOrDate(at, now)].filter(Boolean).join(' · ') : '';
  useLayoutEffect(() => {
    nav.setOptions({
      headerTitle: () => <HeaderAgent who={who} line={line} open={who ? () => nav.navigate('Chat', { agent: who }) : undefined} />,
    }); // the options of the stack's screen, which the app's list of screens does not type
  }, [nav, who, line]);
}

function Whole({ children, bar }: { children: ReactNode; bar?: ReactNode }) {
  return (
    <Screen bar={bar}>
      <ScrollView contentContainerStyle={[requestLayout.page, s.body]} keyboardDismissMode="on-drag" keyboardShouldPersistTaps="handled">
        {children}
      </ScrollView>
    </Screen>
  );
}

type Asked = {
  p: Proposal;
  /** As the daemon has it now. */
  listed?: Proposal;
  /** It waits no more, and how it ended takes the place of its answers. */
  gone: boolean;
};

function ProposalItem({ p, listed, gone }: Asked) {
  const [picked, setPicked] = useState(() => firstWorktrees(p));
  const end = listed && runOutcome(listed);
  const note = useProposalNote(listed ?? p);
  // While it waits it is as the daemon has it now; once answered it stays as it was asked.
  const shown = listed?.state === 'open' ? listed : p;
  const body = !listed && !gone && shown.kind === 'preferences' ? { ...shown, changes: undefined } : shown;
  let bar: ReactNode = <ProposalBar id={shown.id} kind={shown.kind} worktrees={picked} place={shown.hang?.place} />;
  if (end) bar = <EndedBar icon={PROPOSAL_ICON[end.mark]} said={[end.word, end.why].filter(Boolean).join(' · ')} />;
  else if (gone && !listed) bar = <GoneBar />;
  return (
    <Whole bar={bar}>
      <ProposalAsk p={body} worktrees={picked} pick={end ? undefined : setPicked} note={note} />
    </Whole>
  );
}

/** A secret ask: its fields and Save while it waits, then how it ended. */
function SecretItem({ p, listed = p, gone }: Asked) {
  const words = useProposalWords();
  const end = listed.state === 'open' ? null : runOutcome(listed);
  const { body, bar, saved, elsewhere } = useSecretAsk(listed, words.title(listed), !end && !gone);
  const done = listed.secret && secretVerb(listed.secret) === 'delete' ? 'Deleted' : 'Saved';
  let ended: ReactNode = gone && <GoneBar />;
  if (saved) ended = <EndedBar icon={Check} ok said={done} at={saved.at} />;
  else if (elsewhere) ended = <SettledBar settled={elsewhere} />;
  else if (end)
    ended = <EndedBar icon={PROPOSAL_ICON[end.mark]} said={end.mark === 'ok' ? done : end.word} at={listed.settled ?? undefined} />;
  return <Whole bar={bar ?? ended}>{body}</Whole>;
}

/** `gone`: as in Asked. `id`: the prompt the row is about; another one the agent stands on since is a row of its own. */
function PromptItem({ agent, id, gone }: { agent: string; id: string | null; gone: boolean }) {
  const read = useAgentDetail(agent);
  const now = read.data?.prompt;
  const prompt = now?.id === id ? now : undefined;
  const [kept, setKept] = useState(prompt ?? null);
  if (prompt && prompt !== kept) setKept(prompt);
  if (!kept) return <Screen>{read.data ? <Already /> : <ItemWaiting failed={read.isError} retry={read.refetch} />}</Screen>;
  return <PromptWhole agent={agent} p={kept} gone={gone || !prompt} />;
}

function PromptWhole({ agent, p, gone }: { agent: string; p: Prompt; gone: boolean }) {
  const a = usePromptAnswer(agent, p);
  const given = usePromptAnswered(agent, p.id);
  const settled = usePromptSettled(agent, p.id);
  // Its answer shows from the press; a refused one is none, and the buttons are back.
  const ended = gone || given !== undefined || !!settled;
  const name = useNameOf()(agent);
  const nav = useNavigation();
  return (
    <Whole bar={ended ? <PromptEnded p={p} given={given} settled={settled} /> : <PromptBar p={p} a={a} name={name} />}>
      <PromptAsk p={p} a={a} ended={ended ? { given } : undefined} chat={{ name, open: () => nav.navigate('Chat', { agent }) }} />
    </Whole>
  );
}

function PromptEnded({ p, given, settled }: { p: Prompt; given: Choice | undefined; settled?: Settled }) {
  if (settled) return <SettledBar settled={settled} />;
  if (given === undefined) return <GoneBar />;
  const { yes, text } = answerSaid(p, given);
  return <EndedBar icon={yes === false ? X : Check} said={text} />;
}

const s = StyleSheet.create({
  body: { paddingBottom: 32 },
  none: { textAlign: 'center', paddingVertical: 64 },
});

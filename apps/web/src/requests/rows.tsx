import { LoginLine, OfflineLine, type TurnLineProps } from '#src/requests/DeviceLines.tsx';
import { Line } from '#src/requests/Line.tsx';
import { StoppedLine } from '#src/requests/StoppedLine.tsx';
import { useNameOf, useProposalWords, useRead, useWrite } from '@handline/app-data';
import type { PendingRequest, RequestsViewRow } from '@handline/client';
import { askerName, turnRow } from '@handline/app-core/requests';
import { type ReactNode } from 'react';
import { DismissWarning, TurnQuick } from '#src/requests/TurnQuick.tsx';
import { agoOrDate, promptHead, runOutcome } from '@handline/app-core/shared';
import { focusIn } from '#src/layout/focus.ts';
import { chatOf, proposalOf, taskOf } from '#src/layout/kinds.tsx';
import { openSettings } from '#src/settings/open.ts';
import { useLost } from '#src/connection/lost.ts';
import { Button } from '#src/ui/Button.tsx';
import { useCluster } from '#src/connection/clusters.tsx';
import { goToTurnOf } from '#src/tools/TaskTurn.ts';
import { alertWords, slowNote, WARN_WORD } from '#src/requests/warnings.ts';
import { useWarningAction } from '#src/requests/warningAction.tsx';
import { useAccountLabel } from '#src/usage/AccountName.tsx';
import { usePreview, useRefs } from '#src/ui/refs.tsx';
import { Holds } from '#src/requests/Holds.tsx';
import { OpenPage } from '#src/tools/OpenPage.tsx';
import { PromptLine } from '#src/requests/PromptLine.tsx';
import { kindOf } from '#src/requests/KindIcon.tsx';
import { AskLine, RunLine } from '#src/requests/RunLine.tsx';
import { subjectIcon, turnIcon } from '#src/requests/rowIcons.tsx';
import { pullWords } from '#src/requests/PullAnswers.tsx';

// @sort-keys
const ASK: Record<PendingRequest['kind'], string> = {
  allow: 'Allow?',
  ask: 'Question',
  decide: 'Decide',
  warning: 'Warning',
};

/** Where a row opens: its task; for a daemon warning, the account, the chat or the settings it is about; else the asking agent's
 * chat, or Requests. Null for the disk and slow warnings, which open Settings. */
/** A full row's lead: its warning's word; a task's number is in its detail, and a proposal has none. */
export function leadOf(p: PendingRequest): string {
  return p.warning ? WARN_WORD[p.warning.kind] : '';
}

export function turnOpens(p: PendingRequest, asker?: string | null): string | null {
  const w = p.warning;
  if (p.task !== null) return taskOf(p.task);
  // A proposal is answered in the chat of the agent that asked, where its card waits; one the daemon made opens on its own.
  if (p.source === 'proposal' && p.id) return asker ? chatOf(asker) : proposalOf(Number(p.id));
  if (w?.account && w.kind === 'login') return 'usage';
  if (w?.kind === 'disk' || w?.kind === 'slow' || w?.kind === 'github' || w?.kind === 'signin') return null;
  if (w?.agent) return chatOf(w.agent);
  // A permission or a question without a task is asked in the agent's chat.
  return p.agent ? chatOf(p.agent) : 'requests';
}

/** In Requests' own list, a proposal's answers always show; the others' on hover. A turn's Open page shows in their place. */
const answersShown = (p: PendingRequest) => p.source === 'proposal' || 'pull' in p;

/** Something waiting on the founder: what is asked, who asks (an agent, or the daemon itself), how long ago. */
export function TurnLine(props: TurnLineProps) {
  const offline = 'offline_device' in props.p ? (props.p as RequestsViewRow).offline_device : undefined;
  if (offline) return <OfflineLine {...props} offline={offline} />;
  const stopped = 'stopped_agent' in props.p ? (props.p as RequestsViewRow).stopped_agent : undefined;
  if (stopped) return <StoppedLine {...props} stopped={stopped} />;
  const need = 'login_need' in props.p ? (props.p as RequestsViewRow).login_need : undefined;
  return need ? <LoginLine {...props} need={need} /> : <AskedLine {...props} />;
}

function AskedLine({ p, onOpened, until, full, onPick, chosen, word, peek }: TurnLineProps) {
  const nameOf = useNameOf();
  const accountLabel = useAccountLabel();
  const nodes = useRead('node.status', {}).data?.nodes;
  const deviceName = (id: string) => nodes?.find((n) => n.id === id)?.name;
  const refs = useRefs();
  const preview = usePreview();
  const cluster = useCluster();
  const lost = useLost();
  const daemon = p.kind === 'warning' || p.agent === null;
  // A proposal is called by what it does, under it its reason; the daemon's title is `<kind> <agent>`.
  // A Requests row carries its proposal; a row from elsewhere (a workspace page) reads it.
  const carried = 'proposal' in p ? (p as RequestsViewRow).proposal : undefined;
  const listed = useRead('proposal.list', {}, { enabled: carried === undefined && p.source === 'proposal' }).data?.proposals;
  const words = useProposalWords();
  const proposal = carried ?? listed?.find((x) => p.source === 'proposal' && String(x.id) === p.id);
  const opens = turnOpens(p, proposal?.requested_by !== 'human' ? proposal?.requested_by : null);
  const login = p.warning?.kind === 'login' ? p.warning.account : undefined;
  // A notice asks nothing: opening it is reading it, so it goes, as a note does once read.
  const dismiss = useWrite('warning.dismiss');
  const notice = p.warning?.kind === 'notice' && p.id ? p.id : null;
  // In the bell, a warning's button sits at the row's end, before its dismiss.
  const actionOf = useWarningAction();
  const warned = peek && p.source === 'machine' && p.id && p.warning ? actionOf(p.warning) : null;
  // A run on a task is that task's ask: the row is the task's, the run a line under its title, beside another ask it holds.
  const taskRun = p.task !== null && proposal?.kind === 'run' ? proposal : undefined;
  const asks = taskRun && p.ask && !runOutcome(taskRun) ? 2 : 1;
  const agentName = p.agent ? nameOf(p.agent) : undefined;
  const who = taskRun ? agentName : askerName(p, { proposal, nameOf });
  const pull = pullWords(p);
  const prompt = 'prompt' in p ? (p as RequestsViewRow).prompt : undefined;
  const head = prompt ? promptHead(prompt) : undefined;
  const fullMeta = (): ReactNode => {
    if (taskRun) return '';
    if (pull) return pull.meta;
    if (head) return <PromptLine head={head} />;
    if (proposal?.reason) return preview(proposal.reason);
    if (proposal?.run?.state === 'running') return '';
    if (p.ask) return preview(p.ask);
    // the icon and its word already say what it is
    return p.warning ? '' : ASK[p.kind];
  };
  // The list closes on the press: what it opens shows under it.
  const act = () => {
    warned?.run();
    onOpened?.();
  };
  const openLine = () => {
    if (notice && !lost) dismiss.mutate({ id: notice });
    // The task opens at what it asks of the founder, as the Your turn click does.
    if (p.task !== null && p.kind !== 'warning') goToTurnOf(p.task);
    onOpened?.();
  };
  return (
    <Line
      mark={!full || (p as RequestsViewRow).new === true}
      peek={peek}
      row={turnRow(p)}
      word={word}
      onPick={onPick}
      chosen={chosen}
      title={
        pull?.title ||
        (proposal && !taskRun
          ? words.title(proposal)
          : head
            ? refs(head.title)
            : (peek && p.warning && alertWords(p.warning, { nameOf, accountLabel, deviceName })) || refs(p.title))
      }
      icon={full ? subjectIcon(p, kindOf(proposal) ?? undefined) : turnIcon(p)}
      {...(full && {
        lead: leadOf(p),
        who,
        asks: asks > 1 ? `${asks} asks` : undefined,
        wait: until ?? agoOrDate(p.last_at),
        answers: taskRun ? undefined : answersShown(p) ? <TurnQuick p={p} /> : p.page ? <OpenPage agent={p.page.agent} /> : undefined,
        below: (
          <>
            {taskRun && p.task !== null && (
              <span className="flex flex-col gap-1.5 px-2 pb-3">
                {taskRun && p.ask && <AskLine text={preview(p.ask ?? '')} />}
                <RunLine p={taskRun} task={p.task} />
              </span>
            )}
            <Holds p={p} />
          </>
        ),
      })}
      meta={
        full
          ? fullMeta()
          : peek && p.warning
            ? [p.warning.slow && slowNote(p.warning.slow), agoOrDate(p.last_at)].filter(Boolean).join(' · ')
            : [
                until ?? ASK[p.kind],
                daemon ? 'Handline' : nameOf(p.agent!),
                p.task !== null && `T${p.task}`,
                p.ask && preview(p.ask),
                agoOrDate(p.last_at),
              ]
                .filter(Boolean)
                .join(' · ')
      }
      opens={opens}
      here={
        opens
          ? undefined
          : () =>
              openSettings(
                p.warning?.kind !== 'github' && p.warning?.kind !== 'signin'
                  ? { cluster }
                  : cluster
                    ? { section: 'devices', device: p.warning.machine ?? undefined, cluster }
                    : { section: 'account' },
              )
      }
      action={
        warned && (
          <Button size="sm" busy={warned.busy} onClick={act}>
            {warned.label}
          </Button>
        )
      }
      trailing={full && answersShown(p) ? undefined : warned ? <DismissWarning id={p.id!} /> : <TurnQuick p={p} />}
      hint={p.task !== null && (p.kind === 'ask' || p.kind === 'decide') ? `Opens the question in T${p.task}` : undefined}
      focus={login ? () => focusIn('usage', '', login) : undefined}
      onOpen={openLine}
    />
  );
}

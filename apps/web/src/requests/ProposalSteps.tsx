// A proposal's steps as one-line rows between hairlines, in the chat's card and in Requests alike. Waiting, a step that needs the
// founder's word carries its choice; decided, each row says how it ended.
import { MoveAsk } from '#src/requests/MoveAsk.tsx';
import { HangAsk } from '#src/requests/HangAsk.tsx';
import { SecretAsk } from '#src/requests/SecretAsk.tsx';
import { changeRows, refusedStep, type StepRow } from '@handline/app-core/requests';
import { plainRefs, runOutcome } from '@handline/app-core/shared';
import { RunCard } from '#src/chat/RunCard.tsx';
import { useDirectory, useNameOf, useProposalText, useProposalWords } from '@handline/app-data';
import type { Proposal } from '@handline/client';
import { ArrowRight, Check, ChevronDown, Minus, RotateCw, TriangleAlert, X } from 'lucide-react';
import { Fragment, useState, type ReactNode } from 'react';
import { Unfold } from '#src/ui/Grow.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { Segmented } from '#src/ui/Segmented.tsx';
import { CommandText } from '#src/ui/CommandText.tsx';
import { TextChange } from '#src/requests/TextChange.tsx';
import { Button } from '#src/ui/Button.tsx';
import { LinesLoading } from '#src/ui/Loading.tsx';
import { ProposalSaw } from '#src/requests/ProposalSaw.tsx';

export type WorktreeAnswer = 'save' | 'force';
export type Answers = { of: Record<string, WorktreeAnswer>; set: (agent: string, a: WorktreeAnswer) => void };

export function useWorktreeAnswers(): Answers {
  const [of, setOf] = useState<Record<string, WorktreeAnswer>>({});
  return { of, set: (agent, a) => setOf((m) => ({ ...m, [agent]: a })) };
}

/** What decide sends for each retire step that asks: the founder's pick, else the default shown. */
export function worktreesOf(p: Proposal | undefined, answers: Answers): Record<string, WorktreeAnswer> {
  const out: Record<string, WorktreeAnswer> = {};
  for (const c of p?.changes ?? []) {
    const first = c.worktree?.[0];
    if (first) out[c.agent] = answers.of[c.agent] ?? first;
  }
  return out;
}

const WORD: Record<WorktreeAnswer, string> = { save: 'Keep work', force: 'Delete work' };
const KIND: Record<string, string> = { settings: 'Setting', context: 'Prompt', team: 'Workspace', add: 'Add' };
const kindWord = (k: string) => KIND[k] ?? k.charAt(0).toUpperCase() + k.slice(1);
const SHOWN = 5;

/** `ended`: how the decided proposal ended (approved: each step done; else none ran); absent while it waits. */
export function ProposalSteps({ p, ended, answers }: { p: Proposal; ended?: 'done' | 'not_run'; answers?: Answers }) {
  // A secret ask's body has its own fields and its own Deny and Save.
  if (p.kind === 'secret' && p.secret) return <SecretAsk p={p} ask={p.secret} answerable={!ended} />;
  if (p.hang) return <HangAsk p={p} hang={p.hang} />;
  if (p.move) return <MoveAsk move={p.move} />;
  return <Steps p={p} ended={ended} answers={answers} />;
}

function Steps({ p, ended, answers }: { p: Proposal; ended?: 'done' | 'not_run'; answers?: Answers }) {
  const rows = useProposalWords().rows(p);
  const { text, retry } = useProposalText(p);
  const refused = p.state === 'open' ? refusedStep(p.error, p.changes?.length || 1) : null;
  const [more, setMore] = useState(false);
  const keep = useKeepPlace(more);
  const draw = (r: StepRow, k: number) => (
    <Row key={k} r={r} p={p} ended={ended} refused={refused && r.at.includes(refused.at) ? 'Not applied' : null} answers={answers} />
  );
  if (text === 'reading')
    return (
      <div className="py-1.5">
        <LinesLoading lines={2} label="Reading the change" />
      </div>
    );
  if (text === 'failed')
    return (
      <div className="flex min-h-7 items-center gap-3 text-muted">
        Couldn't read the change
        <Button icon={<RotateCw />} onClick={retry}>
          Try again
        </Button>
      </div>
    );
  const head = rows.length > SHOWN ? rows.slice(0, SHOWN - 1) : rows;
  const after = rows.slice(head.length);
  // A text he is asked to allow is never behind the fold.
  const texts = ended ? [] : after.filter((r) => 'step' in r && r.text);
  const rest = after.filter((r) => !texts.includes(r));
  return (
    <div className="flex flex-col divide-y divide-border">
      <ProposalSaw p={p} />
      {head.map(draw)}
      {rest.length > 0 && (
        <div>
          <Unfold open={more} className="flex flex-col divide-y divide-border">
            {rest.map(draw)}
          </Unfold>
          <button
            type="button"
            aria-expanded={more}
            {...keep}
            onClick={() => setMore(!more)}
            className={`flex min-h-7 items-center gap-1 text-muted hover:text-fg ${more ? 'border-t border-border' : ''}`}
          >
            <ChevronDown size={14} className={more ? 'rotate-180' : ''} />
            {more ? 'Show less' : `Show ${rest.length} more`}
          </button>
        </div>
      )}
      {texts.map(draw)}
      {p.state === 'open' && p.error && <Failure why={refused?.why ?? p.error} />}
    </div>
  );
}

type RowProps = { r: StepRow; p: Proposal; ended?: 'done' | 'not_run'; refused: string | null; answers?: Answers };

function Row({ r, p, ended, refused, answers }: RowProps) {
  const nameOf = useNameOf();
  const dir = useDirectory();
  // Waiting, no row has a mark, so a refused one says it in its words' icon and the columns stay in line.
  const mark = !ended ? null : refused ? (
    <X size={14} className="text-danger" aria-label="Refused" />
  ) : ended === 'done' ? (
    <Check size={14} className="text-success" aria-label="Done" />
  ) : ended === 'not_run' ? (
    <Minus size={14} className="text-muted" aria-label="Not run" />
  ) : null;
  // An add's job, the lead's one line of what the agent does, sits muted under its name.
  const job = 'step' in r ? r.step.job : undefined;
  const line = (body: ReactNode, end?: ReactNode, label = kindWord(r.kind)) => (
    <div className={`flex min-h-7 gap-2 py-1 ${job ? 'items-start' : 'items-center'} ${ended === 'not_run' ? 'text-muted' : ''}`}>
      {mark}
      <span className="w-18 shrink-0 text-muted">{label}</span>
      <span className="min-w-0 flex-1">
        {body}
        {job && <span className="block text-xs text-muted">{job}</span>}
      </span>
      {end}
    </div>
  );
  if ('names' in r)
    return line(
      <>
        {r.names.join(', ')}
        {refused && <Said tone="danger">{refused}</Said>}
      </>,
    );
  const s = r.step;
  const who = s.kind === 'rules' && s.agent === 'machine' ? 'this device' : nameOf(s.agent);
  if (r.text && s.after != null)
    return (
      <div className="border-border last:border-b">
        {line(
          <>
            {r.text.who}
            {refused && <Said tone="danger">{refused}</Said>}
          </>,
          undefined,
          r.text.what,
        )}
        <div className="border-t border-border">
          <TextChange before={s.before} after={s.after} waits={!ended} />
        </div>
      </div>
    );
  if (s.kind === 'run') {
    const command =
      p.run?.command ??
      plainRefs(dir, s.diff)
        .split('\n')
        .filter((l) => l.trim())
        .join('\n');
    const end = ended ? runOutcome(p) : null;
    return (
      <div className="flex flex-col gap-1.5 py-1">
        {end ? (
          <RunCard
            end={end}
            command={command}
            terminal={p.run?.terminal}
            proposal={p.id}
            rows={p.run?.output}
            folder={p.run?.cwd ?? ''}
            secrets={p.run?.secrets}
          />
        ) : (
          <CommandText text={command} folder={p.run?.cwd} />
        )}
      </div>
    );
  }
  // A value that is one agent (a rule's Merged by) reads as its name, whatever form of key the line kept.
  const named = (v: string) => v.replace(/^<@(.+)>$/, (_, k: string) => nameOf(k));
  // A schedule's When and Message are its rows' own labels: the title already says it is a schedule and whose.
  if (s.kind === 'schedule')
    return (
      <>
        {changeRows(plainRefs(dir, s.diff), s.kind).map((c, k) => (
          <Fragment key={k}>
            {'text' in c
              ? line(c.text)
              : line(
                  <>
                    {c.from && <span className="text-muted line-through">{c.from}</span>}
                    {c.from && <ArrowRight size={12} className="mx-1 inline text-muted" />}
                    {c.to}
                  </>,
                  undefined,
                  c.what,
                )}
          </Fragment>
        ))}
        {refused && line(<Said tone="danger">{refused}</Said>)}
      </>
    );
  const choices = (s.worktree ?? []).filter((c): c is 'save' | 'force' => c === 'save' || c === 'force');
  const chosen = answers?.of[s.agent] ?? choices[0];
  const changes = changeRows(plainRefs(dir, s.diff), s.kind);
  // A settings step in words alone is a sandbox ask ("run pnpm install outside the sandbox"): its words are the value.
  const sandbox = s.kind === 'settings' && changes.length > 0 && changes.every((c) => 'text' in c);
  const body = (
    <>
      {who}
      {changes.map((c, k) =>
        'text' in c ? (
          <span key={k} className={sandbox ? undefined : 'text-muted'}>
            <span className="text-muted">{' · '}</span>
            {c.text}
          </span>
        ) : (
          <span key={k}>
            <span className="text-muted"> · {c.what} </span>
            {c.from && <span className="text-muted line-through">{named(c.from)}</span>}
            {c.from && <ArrowRight size={12} className="mx-1 inline text-muted" />}
            <span className={c.reset ? undefined : 'font-medium'}>{named(c.to)}</span>
            {c.reset && <span className="text-muted"> default</span>}
          </span>
        ),
      )}
      {refused ? <Said tone="danger">{refused}</Said> : s.preflight && !ended && <Said tone="warning">{s.preflight}</Said>}
    </>
  );
  const pick =
    !ended && answers && choices.length > 1 && chosen ? (
      <Segmented
        label={`Work in ${who}'s worktrees`}
        value={chosen}
        options={choices}
        word={(c) => WORD[c]}
        onChange={(c) => answers.set(s.agent, c)}
      />
    ) : undefined;
  return line(body, pick, sandbox ? 'Sandbox' : undefined);
}

/** One plain line for why a proposal did not go through; the daemon's own words sit behind Details. */
function Failure({ why }: { why: string }) {
  const [open, setOpen] = useState(false);
  const keep = useKeepPlace(open);
  return (
    <div className="flex flex-col gap-1 py-1.5 text-danger">
      <div className="flex items-center gap-2">
        <TriangleAlert size={14} className="shrink-0" aria-hidden />
        <span className="min-w-0 flex-1">Couldn't apply this change</span>
        <button {...keep} type="button" aria-expanded={open} onClick={() => setOpen(!open)} className="shrink-0 text-muted hover:text-fg">
          Details
        </button>
      </div>
      {open && <p className="pl-6 text-sm break-words text-muted">{why}</p>}
    </div>
  );
}

function Said({ tone, children }: { tone: 'warning' | 'danger'; children: ReactNode }) {
  return (
    <span className={tone === 'warning' ? 'text-warning-text' : 'text-danger'}>
      {' · '}
      {tone === 'warning' ? (
        <TriangleAlert size={12} className="mr-1 inline" aria-hidden />
      ) : (
        <X size={12} className="mr-1 inline" aria-label="Refused" />
      )}
      {children}
    </span>
  );
}

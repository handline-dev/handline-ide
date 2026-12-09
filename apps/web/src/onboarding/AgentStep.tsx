// The last step: the first thing to do, then Start makes the one workspace from what the project step picked and opens its lead's chat
// in the mode picked, its first task sent.
import { useCreateProgress, useDirectory, useRead, useRepos, useWrite } from '@handline/app-data';
import { Play, Sparkles } from 'lucide-react';
import { useEffect, useState } from 'react';
import { clonedPath, keepCloned, setStarting, useStarting, type Start } from '#src/onboarding/data/starting.ts';
import { goAgent } from '#src/layout/openTab.tsx';
import { askFocus } from '#src/chat/focusAsked.ts';
import { repoName } from '#src/NewWorkspace.tsx';
import { freeName } from '#src/newTeam.ts';
import { setPicked, usePicked, type Picked } from '#src/onboarding/data/picked.ts';
import { closeOnboarding, useAiTools } from '#src/onboarding/data/progress.ts';
import { factCards, LOOK_AROUND, workspaceNameOf } from '#src/onboarding/firstTask.ts';
import { Choice, StepView } from '#src/onboarding/StepView.tsx';
import { Input } from '#src/ui/Field.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useTakenNames } from '#src/workspace/NameStep.tsx';

const FIX = 'Find what is broken here and fix it.'; // copy-ok: the agent's task
const baseOf = (p: Picked) =>
  p.kind === 'folder' ? workspaceNameOf(p.name) : p.kind === 'clone' ? workspaceNameOf(repoName(p.url)) : p.name;

export function AgentStep() {
  const chosen = usePicked();
  const repo = useRepos().data?.repos[0];
  // Nothing picked in this window (a reload, or the project step passed as done): the project already added.
  const picked: Picked | null = chosen ?? (repo ? { kind: 'folder', path: repo.path, name: repo.name } : null);
  const ai = useAiTools();
  const account = ai.rows.find((r) => r.state === 'ready')?.account ?? undefined;
  const taken = useTakenNames();
  const facts = useRead('repo.facts', { path: picked?.kind === 'folder' ? picked.path : '' }, { enabled: picked?.kind === 'folder' });
  const cards = [
    { title: 'Suggest 3 things to do', note: 'Changes nothing', task: LOOK_AROUND },
    factCards(facts.data)[0] ?? { title: 'Find and fix what is broken', note: '', task: FIX },
  ];
  const [card, setCard] = useState(0);
  const [own, setOwn] = useState('');
  const task = own.trim() || cards[card].task;
  const pickCard = (i: number) => {
    setCard(i);
    setOwn('');
  };
  const create = useWrite('workspace.create');
  const clone = useWrite('folder.clone');
  const started = useStarting();
  const busy = create.isPending || clone.isPending || !!started;
  const make = (name: string, folder?: string) =>
    create.mutate(
      { name, ...(folder ? { folder } : {}), ...(account ? { account } : {}) },
      {
        onSuccess: (r) => {
          setPicked(null);
          setStarting({ operation: (r as { operation: string }).operation, task });
        },
      },
    );
  const copyThen = (url: string, name: string) => {
    const done = clonedPath(url);
    if (done) return make(name, done);
    clone.mutate(
      { url },
      {
        onSuccess: (r) => {
          const path = (r as { path: string }).path;
          keepCloned(url, path);
          make(name, path);
        },
      },
    );
  };
  const start = () => {
    if (!picked || busy) return;
    const name = freeName(baseOf(picked), taken);
    if (picked.kind === 'clone') copyThen(picked.url, name);
    else make(name, picked.kind === 'folder' ? picked.path : undefined);
  };
  return (
    <StepView title="What should it do first?" primary={{ label: 'Start', icon: <Play />, busy, disabled: !picked, onClick: start }}>
      <div role="radiogroup" className="flex flex-col gap-2">
        {cards.map((c, i) => (
          <Choice
            key={c.title}
            picked={!own.trim() && card === i}
            onPick={busy ? undefined : () => pickCard(i)}
            icon={<Sparkles />}
            name={c.title}
            note={c.note || undefined}
          />
        ))}
      </div>
      <Input value={own} disabled={busy} onChange={(e) => setOwn(e.target.value)} placeholder="Your own words" />
    </StepView>
  );
}

/** Mounted at the root while the first workspace is made: sends its first task once the lead is up, then opens the lead's chat. */
export function FirstStart() {
  const s = useStarting();
  return s ? <Starting key={s.operation} start={s} /> : null;
}

function Starting({ start }: { start: Start }) {
  const [sent, setSent] = useState(false);
  const p = useCreateProgress(start.operation, { task: start.task, box: '2h' }, () => setSent(true));
  const state = p.op?.state;
  const sendError = p.ask.error;
  useEffect(() => {
    if (state !== 'failed' && !sendError) return;
    // A refused send is already a toast (the write's own); only the operation's failure is said here.
    if (state === 'failed') toastFailed('Not started', p.op?.message ?? '');
    setStarting(null);
  }, [state, sendError, p.op?.message]);
  const dir = useDirectory();
  // The daemon's result names the new agent as workspace/name, never by its key.
  const [wsName, name] = ((p.op?.result as { agent?: string } | null)?.agent ?? '').split('/');
  const ws = dir.workspaces.find((w) => w.name === wsName)?.key;
  const key = dir.agents.find((a) => a.key === p.agent || (!!ws && a.workspace === ws && a.name === name))?.key;
  useEffect(() => {
    if (!sent || !key) return;
    setStarting(null);
    closeOnboarding();
    askFocus(key);
    goAgent(key);
  }, [sent, key]);
  return null;
}

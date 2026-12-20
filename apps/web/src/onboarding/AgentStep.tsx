// The last step: the first thing to do, then Start makes the one workspace from what the project step picked and opens its lead's chat
// in the mode picked, its first task sent.
import { useKept } from '@handline/app-react';
import { useCreateProgress, useDirectory, useRead, useRepos, useWrite } from '@handline/app-data';
import { CircleDot, FileDiff, FlaskConical, ListTodo, Play, Sparkles, Wrench } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { clonedPath, keepCloned, setStarting, useStarting } from '#src/onboarding/data/starting.ts';
import { goAgent } from '#src/layout/openTab.tsx';
import { askFocus } from '#src/chat/focusAsked.ts';
import { repoName } from '#src/NewWorkspace.tsx';
import { freeName } from '#src/newTeam.ts';
import { setPicked, usePicked, type Picked, type PickedFolder } from '#src/onboarding/data/picked.ts';
import { closeOnboarding, useAiTools } from '#src/onboarding/data/progress.ts';
import { factCards, LOOK_AROUND, workspaceNameOf, type FactKind } from '#src/onboarding/firstTask.ts';
import { Choice, StepView } from '#src/onboarding/StepView.tsx';
import { Input } from '#src/ui/Field.tsx';
import { toastFailed } from '#src/ui/toastFailed.ts';
import { useTakenNames } from '#src/workspace/NameStep.tsx';

const FIX = 'Find what is broken here and fix it.'; // copy-ok: the agent's task
const KIND_ICON: Record<FactKind, ReactNode> = {
  tests: <FlaskConical />,
  issue: <CircleDot />,
  todos: <ListTodo />,
  uncommitted: <FileDiff />,
};
const baseOf = (p: Picked) =>
  p.kind === 'folder' ? workspaceNameOf(p.folders[0].name) : p.kind === 'clone' ? workspaceNameOf(repoName(p.url)) : p.name;

export function AgentStep() {
  const chosen = usePicked();
  const repo = useRepos().data?.repos[0];
  // Nothing picked in this window (a reload, or the project step passed as done): the project already added.
  const picked: Picked | null = chosen ?? (repo ? { kind: 'folder', folders: [{ path: repo.path, name: repo.name }] } : null);
  const first = picked?.kind === 'folder' ? picked.folders[0].path : '';
  const ai = useAiTools();
  const account = ai.rows.find((r) => r.state === 'ready')?.account ?? undefined;
  const taken = useTakenNames();
  const facts = useRead('repo.facts', { path: first }, { enabled: !!first });
  const offered = factCards(facts.data);
  const cards: { title: string; note: string; task: string; icon: ReactNode; more?: number }[] = [
    { title: 'Suggest 3 things to do', note: 'Changes nothing', task: LOOK_AROUND, icon: <Sparkles /> },
    ...(offered.length
      ? offered.map((c) => ({ ...c, icon: KIND_ICON[c.kind] }))
      : [{ title: 'Find and fix what is broken', note: '', task: FIX, icon: <Wrench /> }]),
  ];
  const [cardTask, setCardTask] = useKept('onboarding:card', LOOK_AROUND);
  const card = Math.max(
    0,
    cards.findIndex((c) => c.task === cardTask),
  );
  const [own, setOwn] = useKept('onboarding:own', '');
  const task = own.trim() || cards[card].task;
  const pickCard = (i: number) => {
    setCardTask(cards[i].task);
    setOwn('');
  };
  const create = useWrite('workspace.create');
  const clone = useWrite('folder.clone');
  const addFolder = useWrite('workspace.set');
  const setSetup = useWrite('repo.set');
  const started = useStarting();
  const busy = !!started;
  const folderOf = async (p: Picked) => {
    if (p.kind !== 'clone') return p.kind === 'folder' ? p.folders[0].path : undefined;
    const done = clonedPath(p.url);
    if (done) return done;
    const { path } = (await clone.mutateAsync({ url: p.url })) as { path: string };
    keepCloned(p.url, path);
    return path;
  };
  // Promises, not mutate's callbacks: each step follows the one before even once this step is left or the window closed.
  const start = () => {
    if (!picked || busy) return;
    const name = freeName(baseOf(picked), taken);
    setStarting({ operation: null, task });
    void folderOf(picked)
      .then((folder) => create.mutateAsync({ name, ...(folder ? { folder } : {}), ...(account ? { account } : {}) }))
      .then(async (r) => {
        if (picked.kind === 'folder') await keepFolders(name, picked.folders);
        return r;
      })
      .then(
        (r) => {
          setPicked(null);
          setStarting({ operation: (r as { operation: string }).operation, task });
        },
        () => setStarting(null), // the write's own toast says why
      );
  };
  // The other folders ticked join the workspace, and each Setup ticked is saved; one refused is its write's own toast, the rest go on.
  const keepFolders = async (workspace: string, folders: PickedFolder[]) => {
    for (const f of folders.slice(1)) {
      await addFolder.mutateAsync({ workspace, add_folder: f.path }).catch(() => undefined); // its write's own toast says why
    }
    for (const f of folders) {
      if (f.setup) await setSetup.mutateAsync({ path: f.path, ...f.setup }).catch(() => undefined); // its write's own toast says why
    }
  };
  return (
    <StepView title="What should it do first?" primary={{ label: 'Start', icon: <Play />, busy, disabled: !picked, onClick: start }}>
      <div role="radiogroup" className="flex flex-col gap-2">
        {cards.map((c, i) => (
          <Choice
            key={c.title}
            picked={!own.trim() && card === i}
            onPick={busy ? undefined : () => pickCard(i)}
            icon={c.icon}
            name={c.title}
            note={c.note || undefined}
            aside={c.more ? `+${c.more} ${c.more === 1 ? 'issue' : 'issues'}` : undefined}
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
  return s?.operation ? <Starting key={s.operation} operation={s.operation} task={s.task} /> : null;
}

function Starting({ operation, task }: { operation: string; task: string }) {
  const [sent, setSent] = useState(false);
  const p = useCreateProgress(operation, { task, box: '2h' }, () => setSent(true));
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

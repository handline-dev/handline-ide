import type { Methods } from '@handline/client';
// Settings: the shared runs of This Mac or of one workspace. A shared run is a set of commands only N agents run at once; the others
// wait their turn (hl use). Agents set them; the founder sees them here and may add, change or remove any.
import { useNameOf, useRead, useWrite } from '@handline/app-data';
import { Bot, Check, Clock, Plus, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { Setting } from '#src/settings/Meter.tsx';
import { useMasterWord } from '#src/connection/PlaceWord.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { Input, Select } from '#src/ui/Field.tsx';
import { ModalFrame, confirm, openModal, type Close } from '#src/ui/modal.tsx';

type Run = Methods['run.list']['result']['runs'][number];
type Draft = { name: string; scope: string; cmds: string; at_once: number; why: string };

const MAC = 'mac';

/** Every shared run, This Mac's first and then each workspace's, under its scope's name. */
export function SharedRuns() {
  const nameOf = useNameOf();
  // No event carries an agent's hl use add or a turn taken: read again every 10 s, as This Mac's leases are.
  const list = useRead('run.list', {}, { refetchMs: 10_000 });
  const set = useWrite('run.set');
  const remove = useWrite('run.remove');
  // A run's scope is mac or a workspace's key (w3); the key is sent back, the name shown.
  const named = new Map((useRead('workspaces.list', {}).data?.workspaces ?? []).map((w) => [w.key, w.name]));
  const mac = useMasterWord();
  const scopeWord = (scope: string) => (scope === MAC ? mac.title : (named.get(scope) ?? scope));
  const runs = list.data?.runs ?? [];
  const scopes = [MAC, ...new Set([...named.keys(), ...runs.map((r) => r.scope).filter((x) => x !== MAC)])];
  const target = (scope: string) => (scope === MAC ? { scope: 'mac' as const } : { scope: 'workspace' as const, workspace: scope });
  const edit = (run?: Run) => {
    const save = (d: Draft) =>
      set.mutateAsync({
        ...target(d.scope),
        name: d.name,
        cmds: d.cmds
          .split(',')
          .map((c) => c.trim())
          .filter(Boolean),
        at_once: d.at_once,
        why: d.why,
      });
    void openModal<Draft>((close) => (
      <RunForm run={run} scopes={scopes} scopeWord={scopeWord} presets={list.data?.presets ?? []} save={save} close={close} />
    ));
  };
  const drop = (run: Run) =>
    confirm({
      title: `Remove ${run.name}?`,
      message: 'Paused turns run to their end',
      confirmText: 'Remove',
      icon: <Trash2 size={14} />,
      danger: true,
      run: () => remove.mutateAsync({ ...target(run.scope), name: run.name }),
    });
  return (
    <Setting
      title="Shared runs"
      below={
        runs.length > 0 &&
        scopes
          .filter((sc) => runs.some((r) => r.scope === sc))
          .map((sc) => (
            <div key={sc} className="flex flex-col">
              <h3 className="text-xs font-medium text-muted">{scopeWord(sc)}</h3>
              <ul className="-mx-2 flex flex-col">
                {runs
                  .filter((r) => r.scope === sc)
                  .map((r) => (
                    <li key={r.name} className="flex flex-col gap-1 border-t border-border px-2 py-2 first:border-t-0">
                      <div className="flex items-center gap-3">
                        <span className="min-w-0 flex-1">
                          <span className="text-sm font-medium text-fg">{r.name}</span>
                          <span className="ml-2 font-mono text-xs text-muted">{r.cmds.join(', ')}</span>
                        </span>
                        <span className="text-xs text-muted tabular-nums">{r.at_once} at once</span>
                        <Button variant="ghost" onClick={() => void edit(r)}>
                          Edit
                        </Button>
                        <Button variant="ghost" onClick={() => void drop(r)}>
                          Remove
                        </Button>
                      </div>
                      <span className="text-xs text-muted">{[`Set by ${nameOf(r.set_by)}`, r.why].filter(Boolean).join(' · ')}</span>
                      {r.held.map((h) => (
                        <span key={`h${h.agent}`} className="flex items-center gap-1.5 text-xs text-fg">
                          <Bot size={12} className="text-muted" />
                          {nameOf(h.agent)} has a turn
                        </span>
                      ))}
                      {r.waiting.map((w) => (
                        <span key={`w${w.agent}`} className="flex items-center gap-1.5 text-xs text-muted">
                          <Clock size={12} />
                          {nameOf(w.agent)} waits, {w.position} in line{w.task ? ` (T${w.task})` : ''}
                        </span>
                      ))}
                    </li>
                  ))}
              </ul>
            </div>
          ))
      }
    >
      <span className="flex items-center gap-1 text-sm text-muted">
        {list.data && !runs.length && 'None'}
        <Button variant="ghost" className="-mr-3 text-accent!" icon={<Plus />} onClick={() => void edit()}>
          Add
        </Button>
      </span>
    </Setting>
  );
}

function RunForm({
  run,
  scopes,
  scopeWord,
  presets,
  save,
  close,
}: {
  run?: Run;
  scopes: string[];
  scopeWord: (scope: string) => string;
  presets: string[];
  /** Saves the run; the window closes once the daemon has it, and stays open with the refusal if not. */
  save: (d: Draft) => Promise<unknown>;
  close: Close<Draft>;
}) {
  const saving = useAction();
  const [d, setD] = useState<Draft>({
    name: run?.name ?? '',
    scope: run?.scope ?? MAC,
    cmds: run?.cmds.join(', ') ?? '',
    at_once: run?.at_once ?? 1,
    why: run?.why ?? '',
  });
  const ok = /^[a-z0-9][a-z0-9-]*$/.test(d.name) && d.cmds.trim() !== '' && Number.isInteger(d.at_once) && d.at_once >= 1;
  return (
    <ModalFrame
      title={run ? `Edit ${run.name}` : 'Add a shared run'}
      footer={
        <>
          <Button onClick={() => close()}>Cancel</Button>
          <Button
            variant="primary"
            icon={<Check />}
            disabled={!ok}
            busy={saving.busy}
            onClick={() => void saving.go(() => save(d)).then((done) => done && close(d))}
          >
            Save
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-3 text-sm">
        <label className="flex flex-col gap-1">
          Name
          <Input value={d.name} disabled={!!run} onChange={(e) => setD({ ...d, name: e.target.value })} placeholder="ios-build" />
        </label>
        <label className="flex flex-col gap-1">
          For
          <Select value={d.scope} disabled={!!run} onChange={(e) => setD({ ...d, scope: e.target.value })}>
            {scopes.map((sc) => (
              <option key={sc} value={sc}>
                {scopeWord(sc)}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          Commands
          <Input
            value={d.cmds}
            onChange={(e) => setD({ ...d, cmds: e.target.value })}
            placeholder={presets.join(', ') || 'xcodebuild, tools/check.sh'}
          />
        </label>
        <label className="flex flex-col gap-1">
          At once
          <Input type="number" min={1} value={d.at_once} onChange={(e) => setD({ ...d, at_once: Number(e.target.value) })} />
        </label>
        <label className="flex flex-col gap-1">
          Why
          <Input value={d.why} onChange={(e) => setD({ ...d, why: e.target.value })} />
        </label>
      </div>
    </ModalFrame>
  );
}

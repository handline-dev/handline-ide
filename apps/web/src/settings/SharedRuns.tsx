import type { Methods } from '@handline/client';
// Settings: the shared runs of This Mac or of one workspace. A shared run is a set of commands only N agents run at once; the others
// wait their turn (hl use). Agents set them; the founder sees them here and may add, change or remove any.
import { Linked } from '#src/ui/Markdown.tsx';
import { useNameOf, useRead, useWrite } from '@handline/app-data';
import { Check, Clock, Ellipsis, ListOrdered, Pencil, Plus, Trash2 } from 'lucide-react';
import { Block } from '#src/settings/Meter.tsx';
import { useRef, useState } from 'react';
import { WorkspaceTitle } from '#src/settings/WorkspaceTitle.tsx';
import { useMasterWord } from '#src/connection/PlaceWord.tsx';
import { Button, useAction } from '#src/ui/Button.tsx';
import { Input, Select } from '#src/ui/Field.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { Menu, MenuItem } from '#src/ui/Menu.tsx';
import { confirmAt } from '#src/ui/confirmAt.tsx';
import { ModalFrame, openModal, type Close } from '#src/ui/modal.tsx';

type Run = Methods['run.list']['result']['runs'][number];
type Draft = { name: string; scope: string; cmds: string; at_once: number; why: string };

const MAC = 'mac';

/** Every shared run, This Mac's first and then each workspace's, under its scope's name. */
export function SharedRuns() {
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
  const drop = (anchor: HTMLElement, run: Run) =>
    confirmAt(anchor, {
      title: `Remove ${run.name}?`,
      message: 'Paused turns run to their end',
      confirmText: 'Remove',
      icon: <Trash2 size={14} />,
      danger: true,
      run: () => remove.mutateAsync({ ...target(run.scope), name: run.name }),
    });
  return (
    <Block
      title="Shared runs"
      icon={<ListOrdered size={16} />}
      action={
        <Button size="sm" className="ml-auto" icon={<Plus />} onClick={() => edit()}>
          Add
        </Button>
      }
    >
      {list.data && !runs.length && <p className="px-4 py-2.5 text-sm text-muted">None yet</p>}
      {!!runs.length && (
        <div className="flex flex-col gap-4 px-4 py-3">
          {scopes
            .filter((sc) => runs.some((r) => r.scope === sc))
            .map((sc) => (
              <div key={sc} className="flex flex-col">
                {sc === MAC ? (
                  <h3 className="border-b border-border pb-2 text-sm font-medium text-muted">{scopeWord(sc)}</h3>
                ) : (
                  <WorkspaceTitle ws={sc} name={scopeWord(sc)} />
                )}
                {runs
                  .filter((r) => r.scope === sc)
                  .map((r) => (
                    <RunLine key={r.name} run={r} edit={() => edit(r)} drop={(anchor) => void drop(anchor, r)} />
                  ))}
              </div>
            ))}
        </div>
      )}
    </Block>
  );
}

/** A run on one line: its commands, who runs it and who waits now, how many may at once, and Edit and Remove in its menu. */
function RunLine({ run, edit, drop }: { run: Run; edit: () => void; drop: (anchor: HTMLElement) => void }) {
  const menu = useRef<HTMLButtonElement>(null);
  const nameOf = useNameOf();
  const [first, ...more] = run.waiting;
  const waits = first && (more.length ? `${run.waiting.length} wait` : `${nameOf(first.agent)} waits`);
  return (
    <div className="flex h-9 items-center gap-3 border-b border-border pl-6 text-sm last:border-b-0">
      <span className="flex min-w-0 flex-1 items-baseline gap-2">
        <span className="shrink-0 font-medium text-fg">{run.name}</span>
        <span className="truncate font-mono text-xs text-muted" title={run.cmds.join(', ')}>
          {run.cmds.join(', ')}
        </span>
      </span>
      <span className="flex min-w-0 max-w-1/2 items-center gap-1.5 text-muted">
        {run.held.length > 0 && <span role="img" aria-label="Runs now" className="size-1.5 shrink-0 rounded-full bg-success" />}
        <span className="truncate">{[run.held.map((h) => nameOf(h.agent)).join(', '), waits].filter(Boolean).join(' · ') || 'idle'}</span>
      </span>
      <span className="shrink-0 text-muted tabular-nums">{run.at_once} at once</span>
      <Menu
        align="end"
        trigger={
          <IconButton ref={menu} label={`More for ${run.name}`} className="size-7 rounded-md">
            <Ellipsis size={16} />
          </IconButton>
        }
      >
        <MenuItem icon={<Pencil size={14} />} onClick={edit}>
          Edit
        </MenuItem>
        <MenuItem icon={<Trash2 size={14} />} danger onClick={() => menu.current && drop(menu.current)}>
          Remove
        </MenuItem>
      </Menu>
    </div>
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
  const nameOf = useNameOf();
  const [was] = useState<Draft>({
    name: run?.name ?? '',
    scope: run?.scope ?? MAC,
    cmds: run?.cmds.join(', ') ?? '',
    at_once: run?.at_once ?? 1,
    why: run?.why ?? '',
  });
  const [d, setD] = useState(was);
  const same = d.cmds === was.cmds && d.at_once === was.at_once && d.why === was.why;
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
            disabled={!ok || (!!run && same)}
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
        {run && <p className="text-xs text-muted">Set by {nameOf(run.set_by)}</p>}
        {run?.waiting.map((w) => (
          <p key={w.agent} className="flex items-center gap-1.5 text-xs text-muted">
            <Clock size={12} />
            {nameOf(w.agent)} waits, {w.position} in line
            {w.task ? (
              <>
                {' ('}
                <Linked text={`T${w.task}`} />
                {')'}
              </>
            ) : (
              ''
            )}
          </p>
        ))}
      </div>
    </ModalFrame>
  );
}

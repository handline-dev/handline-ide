// One folder on the project step: its tick, name, path and sessions in 30 days, and under it the worktree setup its own tick confirms.
import type { Methods } from '@handline/client';
import { tilde } from '#src/format/path.ts';

type Setup = Methods['repos.recent']['result']['folders'][number]['setup'];
/** A folder offered: one already added, one the person ran sessions in, one the home scan found, or one chosen with Other folder. */
export type Offered = { path: string; name: string; sessions: number; picked: boolean; setup: Setup | null };

/** The Setup line's words: its install script and the files it copies, as "pnpm install · copies .env". */
export const setupWords = (s: Setup) => [s.script, s.copy.length ? `copies ${s.copy.join(', ')}` : ''].filter(Boolean).join(' · ');

export function FolderRow({
  folder,
  gap,
  ticked,
  setupTicked,
  onTick,
  onSetup,
}: {
  folder: Offered;
  /** The first found folder after the ones worked in: space above it. */
  gap: boolean;
  ticked: boolean;
  setupTicked: boolean;
  onTick: () => void;
  onSetup: () => void;
}) {
  const words = folder.setup ? setupWords(folder.setup) : '';
  return (
    <div className={`flex flex-col gap-1 ${gap ? 'pt-2' : ''}`}>
      <label className="flex cursor-pointer items-center gap-2 text-xs">
        <input type="checkbox" checked={ticked} onChange={onTick} className="size-4 shrink-0 accent-accent" />
        <span className="w-28 shrink-0 truncate text-sm text-fg">{folder.name}</span>
        <span className="min-w-0 flex-1 truncate font-mono text-muted">{tilde(folder.path)}</span>
        {folder.sessions > 0 && (
          <span className="shrink-0 text-muted">
            {folder.sessions} {folder.sessions === 1 ? 'session' : 'sessions'}
          </span>
        )}
      </label>
      {ticked && words && (
        <label className={`flex items-center gap-2 pl-6 text-xs text-muted ${folder.setup?.saved ? '' : 'cursor-pointer'}`}>
          <input
            type="checkbox"
            aria-label={`Setup for ${folder.name}`}
            checked={setupTicked || !!folder.setup?.saved}
            disabled={folder.setup?.saved}
            onChange={onSetup}
            className="size-3.5 shrink-0 accent-accent"
          />
          <span>Setup</span>
          <span className="min-w-0 truncate font-mono">{words}</span>
        </label>
      )}
    </div>
  );
}

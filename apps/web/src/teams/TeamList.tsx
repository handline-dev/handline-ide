// The picker's left list: one row per team, the smallest first as the daemon lists them.
import { BookOpen, Building2, Database, FileText, Globe, Megaphone, Smartphone, User } from 'lucide-react';
import type { ComponentType } from 'react';
import type { TeamTemplate } from '#src/teams/templateSearch.ts';

export const TEAM_ICON: Record<string, ComponentType<{ size?: number; className?: string }>> = {
  'solo-app': User,
  'web-product': Globe,
  'phone-app': Smartphone,
  'app-marketing': Megaphone,
  'open-source-library': BookOpen,
  'content-site': FileText,
  'data-pipeline': Database,
  'product-company': Building2,
};

export function TeamList({
  teams,
  selected,
  onSelect,
}: {
  teams: TeamTemplate[];
  selected: string | null;
  onSelect: (key: string) => void;
}) {
  if (teams.length === 0) return <p className="px-2 py-3 text-sm text-muted">No team matches</p>;
  return (
    <ul className="flex flex-col gap-0.5">
      {teams.map((team) => {
        const Icon = TEAM_ICON[team.key] ?? User;
        const on = team.key === selected;
        return (
          <li key={team.key}>
            <button
              type="button"
              aria-current={on || undefined}
              onClick={() => onSelect(team.key)}
              className={`flex w-full min-w-0 items-center gap-2.5 rounded-md px-2 py-2 text-left ${on ? 'bg-selected' : 'hover:bg-hover'}`}
            >
              <span className={`grid size-7 shrink-0 place-items-center rounded-md bg-hover ${on ? 'text-accent' : 'text-muted'}`}>
                <Icon size={16} />
              </span>
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="flex items-baseline gap-2">
                  <span className="truncate text-sm font-medium">{team.title}</span>
                  <span className="text-xs text-muted tabular-nums">{team.agents.length}</span>
                </span>
                <span className="truncate text-xs text-muted">{team.line}</span>
              </span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}

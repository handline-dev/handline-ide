// What kind of change a proposal asks for, by the icon the app gives that thing, in the amber of a waiting ask; a kind with none
// (a bundle, a run) keeps the lightbulb. One table for Requests rows, groups, the opened view and the chat card.
import {
  CalendarClock,
  FileText,
  FolderPlus,
  GitPullRequest,
  Globe,
  KeyRound,
  Lightbulb,
  Package,
  Pencil,
  Pin,
  ScrollText,
  Settings,
  Trash2,
  UserPlus,
  type LucideIcon,
} from 'lucide-react';

const KIND_ICON: Record<string, LucideIcon> = {
  schedule: CalendarClock,
  settings: Settings,
  context: FileText,
  rules: ScrollText,
  sandbox: Globe,
  add: UserPlus,
  retire: Trash2,
  rename: Pencil,
  team: FolderPlus,
  secret: KeyRound,
  hang: Pin,
  move: Package,
  pull: GitPullRequest,
};

/** The key the icon table reads for a proposal: a workspace move is a call, but has its own icon. */
export const kindOf = (p: { kind?: string | null; move?: unknown } | undefined) => (p?.move ? 'move' : p?.kind);

export function KindIcon({ kind, size = 16, className = '' }: { kind?: string | null; size?: number; className?: string }) {
  const Icon = (kind ? KIND_ICON[kind] : undefined) ?? Lightbulb;
  return <Icon size={size} className={`text-warning-text ${className}`} />;
}

// What kind of change a proposal asks for, by the icon the app gives that thing, in the amber of a waiting ask; a kind with none
// (a bundle, a run) keeps the lightbulb. One table for Requests rows, groups, the opened view and the chat card.
import {
  CalendarClock,
  FileText,
  FolderPlus,
  Globe,
  KeyRound,
  Lightbulb,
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
};

export function KindIcon({ kind, size = 16, className = '' }: { kind?: string | null; size?: number; className?: string }) {
  const Icon = (kind ? KIND_ICON[kind] : undefined) ?? Lightbulb;
  return <Icon size={size} className={`text-warning-text ${className}`} />;
}

import type { promptHead } from '@handline/app-core/shared';

/** Under a prompt's title, in one line: what it wants to do and on what, the command in its own type. */
export function PromptLine({ head }: { head: ReturnType<typeof promptHead> }) {
  const said = head.title !== head.verb && head.verb !== 'Question';
  return (
    <span className="block truncate">
      {said && head.verb}
      {said && head.target && ' · '}
      {head.target && <span className="font-mono text-xs">{head.target}</span>}
      {!said && !head.target && head.line}
    </span>
  );
}

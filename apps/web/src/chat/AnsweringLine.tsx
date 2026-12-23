import { promptHead } from '@handline/app-core/shared';
import { useAgentDetail } from '@handline/app-data';
import { ArrowUp, MessageCircleQuestion } from 'lucide-react';
import { useEffect, useState, type RefObject } from 'react';
import { IconButton } from '#src/ui/IconButton.tsx';

/** Whether `el` is out of `root`'s view; false while either is not drawn. */
export function useOutOfView(root: RefObject<HTMLElement | null>, el: HTMLElement | null): boolean {
  const [out, setOut] = useState(false);
  useEffect(() => {
    if (!el || !root.current) return;
    const seen = new IntersectionObserver(([e]) => setOut(!e.isIntersecting), { root: root.current });
    seen.observe(el);
    return () => {
      seen.disconnect();
      setOut(false);
    };
  }, [root, el]);
  return out;
}

/** Above the box while the open question is scrolled out of view: its words, and an arrow that goes to it. */
export function AnsweringLine({ agent, onJump }: { agent: string; onJump: () => void }) {
  const prompt = useAgentDetail(agent).data?.prompt;
  if (!prompt || prompt.kind === 'permission') return null;
  const question = promptHead(prompt).question ?? promptHead(prompt).title;
  return (
    <div role="status" className="-ml-2 flex min-w-0 items-center gap-1.5 text-xs text-muted">
      <MessageCircleQuestion size={14} className="ml-1 shrink-0 text-warning-text" />
      <span className="min-w-0 flex-1 truncate">Answering: {question}</span>
      <IconButton className="size-6!" label="Go to the question" onClick={onJump}>
        <ArrowUp size={14} />
      </IconButton>
    </div>
  );
}

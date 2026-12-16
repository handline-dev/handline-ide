// A link that opens its page outside the app.
import { ArrowUpRight } from 'lucide-react';

export function OutLink({ href, children }: { href: string; children: string }) {
  return (
    <a href={href} target="_blank" rel="noreferrer" className="flex w-fit shrink-0 items-center gap-1 text-sm text-accent hover:underline">
      {children}
      <ArrowUpRight size={14} />
    </a>
  );
}

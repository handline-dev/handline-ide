// The AI tools a person connects: each one's name, the plan it runs on, and its mark.
type Vendor = { name: string; mark: string; tone: string; plan: string };
const VENDOR: Record<string, Vendor> = {
  claude: { name: 'Claude Code', mark: 'CC', tone: 'bg-warning text-bg', plan: 'Claude plan' },
  codex: { name: 'Codex', mark: 'CX', tone: 'bg-fg text-bg', plan: 'ChatGPT plan' },
};
export const vendorOf = (v: string): Vendor => VENDOR[v] ?? { name: v, mark: v.slice(0, 2).toUpperCase(), tone: 'bg-fg text-bg', plan: '' };

export function Mark({ vendor }: { vendor: string }) {
  const v = vendorOf(vendor);
  return <span className={`flex size-7 shrink-0 items-center justify-center rounded-sm text-xs font-semibold ${v.tone}`}>{v.mark}</span>;
}

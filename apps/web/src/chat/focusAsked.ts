// The message box that is to take the cursor: a chat opened ready to type in (a new agent's, a new workspace's lead's), and the box
// something was just attached to, however it came (picked, dropped, pasted, marked up, sent from another tab), so Enter sends it.

/** An ask no box took within this is dropped: a chat opened later is opened for something else. */
export const ASK_MS = 10_000;
/** When each agent's box was asked for with none there. */
const asked = new Map<string, number>();
// Each agent's boxes on the page, the one drawn or used last at the end: a chat can be open twice, and each box has its own words.
const boxes = new Map<string, HTMLElement[]>();
const without = (agent: string, box: HTMLElement) => (boxes.get(agent) ?? []).filter((b) => b !== box);

/** `agent`'s message box takes the cursor: the one in `near` (where the files were let go), else the one drawn or used last that can;
 *  with none, the next one drawn. */
export function askFocus(agent: string, near?: Element | null) {
  const all = [...(boxes.get(agent) ?? [])].reverse();
  for (const box of [...all.filter((b) => near?.contains(b)), ...all]) {
    box.focus();
    if (document.activeElement === box) return;
  }
  asked.set(agent, Date.now());
}

export const isBoxOf = (agent: string, el: Element) => !!boxes.get(agent)?.some((b) => b === el);

/** `box` is a message box of `agent`, taking the cursor now when it was asked to; returns the call that ends it. */
export function takesFocus(agent: string, box: HTMLElement): () => void {
  const last = () => void boxes.set(agent, [...without(agent, box), box]);
  last();
  box.addEventListener('focus', last);
  const at = asked.get(agent);
  asked.delete(agent);
  if (at !== undefined && Date.now() - at < ASK_MS) box.focus();
  return () => {
    box.removeEventListener('focus', last);
    boxes.set(agent, without(agent, box));
  };
}

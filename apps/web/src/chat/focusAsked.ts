// A chat opened ready to type in: a new agent's, or a new workspace's lead's, takes the cursor in its message box as it is drawn.
const asked = new Set<string>();

/** The next message box drawn for `agent` takes the cursor. */
export const askFocus = (agent: string) => void asked.add(agent);

/** Whether `agent`'s box was asked to take the cursor; true once per ask. */
export const takeFocus = (agent: string) => asked.delete(agent);

// Whether the apps offer an agent's own terminal (its tab, Open terminal, /terminal, its Claude Code session, the terminal fixes). Agents
// run in Chat, so it is off; the code stays, and on: true brings every one of them back (tests of those parts set it). A person's own shell
// is not this.
export const agentTerminal = { on: false };

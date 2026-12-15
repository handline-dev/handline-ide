// Each agent's own values for the per-agent settings keys (setting.set at an agent); null takes one back to the shared value.
export class Overrides {
  private byAgent = new Map<string, Record<string, unknown>>();
  /** The agent whose values an agent runs with: a temp's is the one it was hired from. */
  private agentOf: (agent: string) => string;
  constructor(agentOf: (agent: string) => string) {
    this.agentOf = agentOf;
  }
  of(agent: string): Record<string, unknown> {
    return this.byAgent.get(this.agentOf(agent)) ?? {};
  }
  /** settings.get: with `agent`, that agent's own values beside the shared ones. */
  read<S extends object>(settings: S, agent: unknown): S {
    return typeof agent === 'string' ? { ...settings, overrides: this.of(agent) } : settings;
  }
  /** A config.yaml value setting.set writes: with `agent`, keeps the changes as its own and says so; without, leaves them to the shared values. */
  set(agent: unknown, changes: unknown): boolean {
    if (typeof agent !== 'string') return false;
    const own: Record<string, unknown> = { ...this.of(agent), ...(changes as object) };
    for (const [k, v] of Object.entries(own)) if (v === null) delete own[k];
    this.byAgent.set(this.agentOf(agent), own);
    return true;
  }
}

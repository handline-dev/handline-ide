// The calls that drive an agent's session, its input and its prompts: each is one daemon call, on whatever connection `call` uses.
import type { MethodName, Methods, Prompt } from '#src/protocol.ts';
import { toBase64 } from '#src/byte-terminal-view.ts';
import type { CallParams, HelloResult } from '#src/client-options.ts';

export abstract class SessionControl {
  abstract hello: HelloResult | null;
  abstract call<M extends MethodName>(method: M, params: CallParams<M>): Promise<Methods[M]['result']>;

  startSession(agent: string, account?: string) {
    return this.call('session.start', { agent, account });
  }
  restartSession(agent: string, { fresh = false } = {}) {
    return this.call('session.restart', { agent, fresh });
  }
  parkSession(agent: string) {
    return this.call('session.park', { agent });
  }
  stopSession(agent: string, mode: 'exit' | 'close' | 'kill') {
    return this.call('session.stop', { agent, mode });
  }
  /** `enter: false` types without pressing Enter; Enter is its own keystroke. */
  sendInput(agent: string, text: string, enter = true) {
    return this.call('session.input', { agent, text, enter });
  }
  /** True when the daemon serves the bytes format: typing then goes through `terminal.input`, which `screen_blocker` does not refuse. */
  get typesBytes(): boolean {
    return !!this.hello?.capabilities.terminal_format?.includes('bytes');
  }
  /** The `terminal.input` params for typed text; Enter is a carriage return. */
  typedBytes(terminal: string, text: string, { enter }: { enter: boolean }) {
    return { terminal, data: toBase64(new TextEncoder().encode(enter ? `${text}\r` : text)) };
  }
  sendKeys(agent: string, ...keys: string[]) {
    return this.call('session.keys', { agent, keys });
  }
  interrupt(agent: string) {
    return this.call('session.interrupt', { agent });
  }
  async openPrompts(agent: string): Promise<Prompt[]> {
    return (await this.call('prompt.list', { agent })).prompts;
  }
  /** Names the prompt answered: one already answered or gone is refused, gate `prompt_settled` (data.prompt says how it ended), and nothing is sent. */
  answerPrompt(agent: string, prompt: string, choice: string | { text: string }) {
    return this.call('prompt.answer', { agent, prompt, choice });
  }
  /** `force` replaces a person or device that holds the input; the holder is told. */
  takeInput(agent: string, force = false) {
    return this.call('input.take', force ? { agent, force } : { agent });
  }
  releaseInput(agent: string) {
    return this.call('input.release', { agent });
  }
}

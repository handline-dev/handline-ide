import { setTimeout as sleep } from 'node:timers/promises';
import { Missing } from './results.mjs';

export async function poll(what, read, accept, timeout = 30_000, classify) {
  const end = Date.now() + timeout;
  let last;
  let lastError;
  do {
    try { last = await read(); lastError = undefined; }
    catch (error) { lastError = error; await sleep(250); continue; }
    if (accept(last)) return last;
    await sleep(250);
  } while (Date.now() < end);
  if (lastError) {
    if (lastError.message.includes('relay: no main computer answered on the relay')) {
      throw new Missing(`${what}: ${lastError.message}`, { cause: lastError });
    }
    if (classify?.(lastError)) throw new Missing(`${what}: Mini sleep step: passed; ${lastError.message}`, { cause: lastError });
    throw lastError;
  }
  const seen = JSON.stringify(last);
  throw new Missing(`${what}: last seen ${seen && seen.length > 300 ? `${seen.slice(0, 300)}…` : seen}`);
}

export function missingSleepingBoard(error, slept) {
  const evidence = error.benchDoors;
  if (!slept || !evidence?.direct || !evidence.relay || evidence.direct === evidence.relay || !evidence.failures || !evidence.state) return false;
  const { state, direct, relay, failures } = evidence;
  let loopback;
  try { loopback = new URL(relay).hostname; } catch { return false; }
  return state.relayListed === true && state.engineFailed === false && state.master === false &&
    ['127.0.0.1', '[::1]'].includes(loopback) &&
    failures.some((failure) => failure.url === direct && ['RPC connection failed', 'RPC connection timed out'].includes(failure.error)) &&
    failures.some((failure) => failure.url === relay && failure.error === 'RPC connection failed');
}

export function expectations(device) {
  const resolve = (value) => typeof value === 'string' ? device(value) : value;
  return {
    shown: (which, text) => poll(`${resolve(which).name} shows ${text}`, () => resolve(which).text(), (value) => value.includes(text)),
    notShown: (which, text) => poll(`${resolve(which).name} does not show ${text}`, () => resolve(which).text(), (value) => !value.includes(text)),
    board: (which, master, { slept = false } = {}) => poll(`${resolve(which).name} reads ${master} as main`, async () => ({
      actual: (await resolve(which).rpc('node.status')).master?.id, expected: await resolve(master).node(),
    }), (value) => !!value.actual && value.actual === value.expected, 30_000, (error) => missingSleepingBoard(error, slept)),
    task(which, id) {
      const current = resolve(which);
      const task = () => current.rpc('task.get', { task: Number(id) });
      return {
        state: (state) => poll(`task ${id} state ${state}`, task, (value) => value.state === state),
        reasonShown: (text) => poll(`task ${id} reason ${text}`, () => current.text(), (value) => value.includes(text)),
        runsOn: async (name, { settleMs = 0 } = {}) => {
          let since = 0;
          return poll(`task ${id} runs on ${name}`, async () => {
            const value = await task();
            if (!value.acting || value.state !== 'doing') return null;
            const agents = (await current.rpc('agents.list')).agents;
            const actor = agents.find((agent) => agent.key === value.acting) ?? agents.find((agent) => agent.name === value.acting);
            return { node: actor?.node, task: actor?.task?.id, expected: await resolve(name).node() };
          }, (value) => {
            if (!value?.node || value.node !== value.expected || Number(value.task) !== Number(id)) {
              if (since) throw new Error(`task ${id} moved during the settle window`);
              return false;
            }
            since ||= Date.now();
            return Date.now() - since >= settleMs;
          }, Math.max(30_000, settleMs + 20_000));
        },
        landedCount: async () => (await task()).deliveries.filter((entry) => entry.outcome === 'landed').length,
        deliveredOnce: async (baseline, { settleMs = 10_000 } = {}) => {
          if (!Number.isInteger(baseline) || baseline < 0) throw new Error('capture the landed count before the action');
          let since = 0;
          return poll(`task ${id} delivered once`, async () => (await task()).deliveries.filter((entry) => entry.outcome === 'landed').length,
            (count) => {
              if (count > baseline + 1) throw new Error(`task ${id} has ${count - baseline} new deliveries`);
              if (count !== baseline + 1) { since = 0; return false; }
              since ||= Date.now();
              return Date.now() - since >= settleMs;
            }, Math.max(30_000, settleMs + 20_000));
        },
      };
    },
  };
}

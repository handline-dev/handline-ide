// What the daemon refuses of a call that its params in contract/spec do not say alone: one param against another, and bounds the spec words only in text. Each rule names the param it faults.
import { invalidParams } from '#src/errors.ts';

type Params = Record<string, unknown>;
const given = (v: unknown) => v !== undefined && v !== null;
const outside = (v: unknown, low: number, high: number) => given(v) && (typeof v !== 'number' || v < low || v > high);

const BASE64 = /^[A-Za-z0-9+/]*={0,2}$/;

function checkChatSend(p: Params) {
  const none = (v: unknown) => !Array.isArray(v) || v.length === 0;
  if (Array.isArray(p.refs) && p.refs.length === 0) throw invalidParams('refs is 1 to 20 absolute paths', 'refs');
  if (typeof p.body === 'string' && p.body.trim() === '' && none(p.refs) && none(p.attachments))
    throw invalidParams('body is not empty', 'body');
  if (given(p.task) && given(p.parent)) throw invalidParams('a task has no parent', 'parent');
  if (given(p.task) && !none(p.attachments)) throw invalidParams('attachments do not go with a task', 'attachments');
}

function checkTerminalInput(p: Params) {
  const data = String(p.data ?? '');
  const size = Buffer.byteLength(data, 'base64');
  if (!data || !BASE64.test(data) || data.length % 4 !== 0 || size > 16384) throw invalidParams('data is 1 to 16384 bytes, base64', 'data');
}

const RULES: Record<string, (p: Params) => void> = {
  'chat.send': checkChatSend,
  'session.stop'(p) {
    if (p.fresh === true && p.mode !== 'close') throw invalidParams('fresh goes with mode close', 'fresh');
  },
  'session.start'(p) {
    if (given(p.account)) throw invalidParams('a start takes no account: the agent keeps its own', 'account');
  },
  'terminal.attach'(p) {
    if (given(p.agent) === given(p.terminal)) throw invalidParams('name an agent or a terminal, not both or neither', 'agent');
    if (outside(p.history, 0, Number.MAX_SAFE_INTEGER)) throw invalidParams('history is a count of lines', 'history');
  },
  'terminal.history'(p) {
    if (outside(p.limit, 1, Number.MAX_SAFE_INTEGER)) throw invalidParams('limit is a positive count', 'limit');
  },
  'terminal.resize'(p) {
    if (outside(p.cols, 10, 500)) throw invalidParams('cols is 10 to 500', 'cols');
    if (outside(p.rows, 3, 200)) throw invalidParams('rows is 3 to 200', 'rows');
  },
  'terminal.input': checkTerminalInput,
};

export const checkRules = (method: string, p: Params) => RULES[method]?.(p);

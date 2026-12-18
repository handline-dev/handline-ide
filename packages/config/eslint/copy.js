// Every string a screen shows is a short label in the chosen words (docs/copy.md), wherever it is written; strings no screen
// shows (imports, keys, compared values, class names, code) are left out. Old sentences sit in copy-baseline.json, which only
// shrinks; a line that really needs a sentence carries `copy-ok` in a comment.
import { readFileSync } from 'node:fs';
import path from 'node:path';

export const MAX_WORDS = 6;
const repo = path.resolve(import.meta.dirname, '../../..');

export const isSentence = (s) => {
  const t = s.replace(/\s+/g, ' ').trim();
  if (!/[A-Za-z]/.test(t)) return false;
  return /[^.]\.$/.test(t) || t.split(' ').filter((w) => /[\p{L}\p{N}…]/u.test(w)).length > MAX_WORDS;
};

/** Old words for one thing that has a chosen word (docs/copy.md): the pattern and the word to say. */
export const BANNED = [
  ['Needs you', 'Your turn'],
  ['Waiting for you', 'Your turn'],
  ['Waiting on you', 'Your turn'],
  ['Waits? on you', 'Your turn'],
  ['Ready for you', 'Ready'],
  ['Decisions?', 'Your turn'],
  ['On hold', 'Paused'],
  ['Blocked', 'Waiting on'],
  ['(?<!main )computers?', 'device'],
  ['machines?', 'device'],
  ['main device', 'the main computer'],
  ['Founder', 'You'],
  ['daemon', 'say what the person sees: Connected, Handline service'],
  ['Add workspace', 'New workspace'],
  ['Add a workspace', 'New workspace'],
  ['Make your workspace', 'New workspace'],
  ['Office board', 'Workspace page'],
  ['OK given', 'Approved'],
  ['Queued', 'Waiting'],
  ['Not a reply', 'say what the message is'],
  ['Take back', 'Withdraw'],
  ['Unmark', 'Clear the mark'],
  ['No terminal', 'say what the person can do instead'],
  ['has not looked at it yet', 'Waiting to start'],
  ['Pair(ed|ing)?', 'Connect'],
  ['Revoke', 'Remove'],
  ['Compacted', 'Conversation summarized'],
  ['Clone', 'Get from a link'],
  ['Diff', 'Changes'],
  ['API prices', 'list prices'],
  ['Land by', 'Merged by'],
  ['next session', 'From its next start'],
];
const bannedRe = new RegExp(`\\b(?<word>${BANNED.map(([w]) => w).join('|')})\\b`, 'i');
const exactRe = [
  [/^Resume$/, 'Continue'],
  [/^YOU$/, 'You'],
  [/\bHR\b/, 'say the role'],
];
export const bannedWord = (s) =>
  s.match(bannedRe)?.groups?.word ?? exactRe.find(([re]) => re.test(s.trim()))?.[0].source.replace(/[\^$]|\\b/g, '') ?? null;
const sayFor = (word) => (BANNED.find(([w]) => new RegExp(`^${w}$`, 'i').test(word)) ?? exactRe.find(([re]) => re.test(word)))?.[1];

const anyOf = (names) => new RegExp(`^(${names.join('|')})$`);
// A JSX attribute or object key whose strings are never shown.
const HIDDEN_KEY = anyOf([
  ...['className', 'class', 'style', 'id', 'key', 'href', 'src', 'type', 'role', 'd', 'viewBox', 'fill', 'stroke', 'htmlFor', 'rel'],
  ...['target', 'method', 'accept', 'autoComplete', 'inputMode', 'pattern', 'name', 'value', 'defaultValue', 'lang', 'dir'],
  ...['tabIndex', 'data-.*', 'aria-(controls|labelledby|describedby|live|haspopup|current)', 'width', 'height', 'points', 'xmlns'],
  ...['path', 'to', 'icon', 'kind', 'tone', 'variant', 'size', 'side', 'align', 'cmd', 'command', 'shortcut', 'keys?', 'testid', 'as'],
  ...['mode', 'state', 'status', 'channel', 'event', 'url', 'cwd', 'file', 'folder', 'sha', 'ref', 'query', 'args', 'argv', 'env'],
  ...['animation', 'transform', 'transformOrigin', 'transition', 'filter', 'clipPath', 'font', 'fontFamily', 'boxShadow'],
  ...['background', 'backgroundImage', 'mask', 'maskImage', 'WebkitMaskImage', 'gridTemplateColumns', 'gridTemplateAreas'],
]);
// A call whose string arguments are never shown.
const HIDDEN_CALL = anyOf([
  ...['cn', 'clsx', 'cx', 'twMerge', 'cva', 'tv', 'require', 'import', 'querySelector(All)?', 'getElementById', 'closest', 'matches'],
  ...['matchMedia', 'addEventListener', 'removeEventListener', 'dispatchEvent', 'getItem', 'setItem', 'removeItem', 'getAttribute'],
  ...['setAttribute', 'removeAttribute', 'getPropertyValue', 'setProperty', 'startsWith', 'endsWith', 'includes', 'indexOf'],
  ...['split', 'replace', 'replaceAll', 'match', 'test', 'exec', 'RegExp', 'join', 'resolve', 'relative', 'dirname', 'basename'],
  ...['spawn', 'spawnSync', 'execFile', 'execFileSync', 'execSync', 'fork', 'handle', 'on', 'once', 'off', 'invoke', 'send', 'emit'],
  ...['call', 'request', 'subscribe', 'fetch', 'URL', 'URLSearchParams', 'Symbol', 'debug', 'log', 'info', 'warn', 'trace'],
  ...['assertNever', 'createElement', 'keyFor', 'get', 'has', 'delete', 'set', 'postMessage', 'openExternal', 'showItemInFolder'],
  ...['registerProtocol', 'setPath', 'getPath', 'define', 'createContext', 'mark', 'measure', 'readFile', 'readFileSync', 'writeFile'],
  ...['writeFileSync', 'writeSync', 'write', 'existsSync', 'mkdirSync', 'stat', 'statSync', 'appendFile', 'appendFileSync', 'rm'],
  ...['rmSync', 'access', 'accessSync', 'toLocaleString', 'toLocaleDateString', 'toLocaleTimeString', 'DateTimeFormat'],
  ...['NumberFormat', 'RelativeTimeFormat', 'padStart', 'padEnd', 'localeCompare', 'sql', 'prepare', 'bad', 'refuse'],
  ...['traceResize', 'stopHolder'],
]);
// A variable whose name says it holds code, not words.
const CODE_NAME =
  /class|Class|CLASS|cls|Cls|style|Style|STYLE|selector|SELECTOR|Re$|RE$|KEY$|Key$|key$|path|Path|PATH|url|Url|URL|GLSL|VERTEX|FRAGMENT|SHADE|PAINTER|SHADER/;
// The expressions that only pass a string on to their parent: a ternary, a || or ??, a template, an array, an `as`.
const PASSING = new Set(['ConditionalExpression', 'LogicalExpression', 'TemplateLiteral', 'TSAsExpression', 'TSSatisfiesExpression']);
for (const t of ['ArrayExpression', 'JSXExpressionContainer', 'SpreadElement']) PASSING.add(t);
const passes = (at) => PASSING.has(at.type) || (at.type === 'BinaryExpression' && at.operator === '+');
const NEVER_SHOWN = new Set(['ImportDeclaration', 'ExportNamedDeclaration', 'ExportAllDeclaration', 'ImportExpression', 'TSLiteralType']);
for (const t of [
  'TSExternalModuleReference',
  'TSModuleDeclaration',
  'SwitchCase',
  'TaggedTemplateExpression',
  'MemberExpression',
  'BinaryExpression',
])
  NEVER_SHOWN.add(t);
const CODE_TOKEN = /[-:/\\[\]=_{}<>$@#|*~^`%&;]|\w\(|^\.|^\d/;
const CSS = /\b(translate|matrix|rgba?|hsla?|var|calc|linear-gradient|radial-gradient|cubic-bezier|url)\(/;
const WORD = /^[A-Za-z][A-Za-z']*[,.:;!?…)]*$/;
const SCRIPT = /=>\s*\{|\bfunction\s*\(/;

/** True when the text reads as words a person would read, not a class list, a command or a code. */
export const readsAsText = (s) => {
  const t = s.replace(/\s+/g, ' ').trim();
  if (!/[A-Za-z]{2}/.test(t) || CSS.test(t) || SCRIPT.test(t)) return false;
  const tokens = t.split(' ');
  if (tokens.length === 1) return /^[A-Z][a-z]/.test(t) && !CODE_TOKEN.test(t) && !/[A-Z].*[A-Z]/.test(t.slice(1));
  const words = tokens.filter((w) => WORD.test(w)).length;
  const code = tokens.filter((w) => CODE_TOKEN.test(w) && !WORD.test(w)).length;
  return words >= 2 && code * 2 < tokens.length;
};

const calleeName = (callee) => {
  if (!callee) return '';
  if (callee.type === 'Identifier') return callee.name;
  if (callee.type === 'MemberExpression' && !callee.computed) {
    if (callee.object.type === 'Identifier' && callee.object.name === 'console') return 'log';
    return callee.property.name;
  }
  return '';
};

const keyName = (key) => (key.type === 'Identifier' ? key.name : key.type === 'Literal' ? String(key.value) : '');

/** False when the string sits where no screen shows it; 'detail' for a raw error's words, which go behind Details. */
function shown(node) {
  let child = node;
  let at = node.parent;
  while (at && passes(at)) {
    if (at.type === 'ConditionalExpression' && at.test === child) return false;
    child = at;
    at = at.parent;
  }
  if (!at) return true;
  if (NEVER_SHOWN.has(at.type)) return false;
  switch (at.type) {
    case 'ExpressionStatement':
      return !at.directive;
    case 'Property':
      return at.key !== child && !HIDDEN_KEY.test(keyName(at.key));
    case 'JSXAttribute':
      return !HIDDEN_KEY.test(typeof at.name.name === 'string' ? at.name.name : at.name.name.name);
    case 'NewExpression':
      return /Error$/.test(calleeName(at.callee)) ? 'detail' : !HIDDEN_CALL.test(calleeName(at.callee));
    case 'CallExpression':
      if (/Error$/.test(calleeName(at.callee))) return 'detail';
      return !HIDDEN_CALL.test(calleeName(at.callee));
    case 'VariableDeclarator':
      return !(at.id.type === 'Identifier' && CODE_NAME.test(at.id.name));
    case 'AssignmentExpression':
      return !(at.left.type === 'MemberExpression' && /^(className|innerHTML|href|src|id)$/.test(at.left.property?.name ?? ''));
    default:
      return true;
  }
}

const norm = (s) => s.replace(/\s+/g, ' ').trim();

const savedBaseline = () => {
  const text = readFileSync(path.join(import.meta.dirname, 'copy-baseline.json'), 'utf8');
  return JSON.parse(text);
};

export const copyRule = {
  meta: {
    type: 'problem',
    schema: [{ type: 'object', properties: { baseline: { type: 'object' } }, additionalProperties: false }],
    messages: {
      sentence: 'Screen text is a label, not a sentence ({{text}}): say it with the layout, an icon or the button (docs/copy.md).',
      banned: 'Use "{{say}}", not "{{word}}" (docs/copy.md).',
      stale: 'Not a sentence any more, or gone: remove "{{text}}" from packages/config/eslint/copy-baseline.json.',
    },
  },
  create(context) {
    const rel = path.relative(repo, context.filename).split(path.sep).join('/');
    const baseline = context.options[0]?.baseline ?? savedBaseline();
    const left = new Map();
    for (const s of baseline[rel] ?? []) left.set(s, (left.get(s) ?? 0) + 1);
    const check = (at, raw) => {
      const text = norm(raw);
      const where = readsAsText(text) && shown(at);
      if (!where) return;
      const line = context.sourceCode.lines[at.loc.start.line - 1];
      if (line.includes('copy-ok')) return;
      const word = bannedWord(text);
      if (word) context.report({ node: at, messageId: 'banned', data: { word, say: sayFor(word) ?? 'the chosen word' } });
      // A raw error from below is a detail behind the headline (docs/copy.md rule 4): its words count, its length does not.
      if (where === 'detail' || !isSentence(text)) return;
      if ((left.get(text) ?? 0) > 0) {
        left.set(text, left.get(text) - 1);
        return;
      }
      context.report({ node: at, messageId: 'sentence', data: { text: text.slice(0, 60) } });
    };
    return {
      JSXText: (node) => check(node, node.value),
      Literal: (node) => {
        if (typeof node.value === 'string') check(node, node.value);
      },
      TemplateLiteral: (node) => {
        const text = node.quasis.map((q) => q.value.cooked ?? '').join(' … ');
        check(node, text);
      },
      'Program:exit'(node) {
        for (const [text, n] of left) if (n > 0) context.report({ node, messageId: 'stale', data: { text: text.slice(0, 60) } });
      },
    };
  },
};

/** The copy rule over every file a screen's strings are written in. */
export const copy = {
  files: ['src/**/*.{ts,tsx}'],
  plugins: { handline: { rules: { copy: copyRule } } },
  rules: { 'handline/copy': 'error' },
};

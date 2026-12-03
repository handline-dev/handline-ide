// Readability rules no core rule covers.
const MATCHERS = new Set(['match', 'exec', 'matchAll']);

const unwrap = (n) => (n && (n.type === 'ChainExpression' || n.type === 'AwaitExpression') ? unwrap(n.expression) : n);
const isMatchCall = (n) => {
  const c = unwrap(n);
  return c?.type === 'CallExpression' && c.callee.type === 'MemberExpression' && MATCHERS.has(c.callee.property.name);
};

/** Whether identifier `id` holds a regex match: assigned from match/exec, or the loop value of a matchAll. */
function holdsMatch(context, id) {
  const scope = context.sourceCode.getScope(id);
  let s = scope;
  let variable;
  while (s && !variable) {
    variable = s.set.get(id.name);
    s = s.upper;
  }
  if (!variable) return false;
  return variable.defs.some((d) => {
    const decl = d.node;
    if (decl.type !== 'VariableDeclarator') return false;
    if (isMatchCall(decl.init)) return true;
    const loop = decl.parent?.parent;
    return loop?.type === 'ForOfStatement' && isMatchCall(loop.right);
  });
}

const groupIndex = {
  meta: { type: 'suggestion', schema: [], messages: { index: 'Name the regex group, (?<name>...), and read m.groups.name.' } },
  create(context) {
    return {
      MemberExpression(node) {
        if (!node.computed || node.property.type !== 'Literal' || typeof node.property.value !== 'number') return;
        if (node.property.value < 1) return;
        const obj = unwrap(node.object);
        if (isMatchCall(obj) || (obj.type === 'Identifier' && holdsMatch(context, obj))) context.report({ node, messageId: 'index' });
      },
      VariableDeclarator(node) {
        if (node.id.type !== 'ArrayPattern' || !isMatchCall(node.init)) return;
        if (node.id.elements.slice(1).some(Boolean)) context.report({ node: node.id, messageId: 'index' });
      },
    };
  },
};

const MAX_HANDLER_LINES = 3;
const handlerLines = {
  meta: { type: 'suggestion', schema: [], messages: { long: 'An inline handler over 3 lines: name it above the return.' } },
  create(context) {
    return {
      'JSXAttribute > JSXExpressionContainer > :function'(fn) {
        const attr = fn.parent.parent;
        if (!/^on[A-Z]/.test(attr.name.name)) return;
        if (fn.loc.end.line - fn.loc.start.line + 1 > MAX_HANDLER_LINES) context.report({ node: fn, messageId: 'long' });
      },
    };
  },
};

const MAX_COMMENT_LINES = 3;
const commentLines = {
  meta: { type: 'suggestion', schema: [], messages: { long: 'A comment over 3 lines: keep only the why.' } },
  create(context) {
    return {
      Program() {
        const { sourceCode } = context;
        const ownLine = (c) => !sourceCode.lines[c.loc.start.line - 1].slice(0, c.loc.start.column).trim();
        const comments = sourceCode.getAllComments().filter((c) => c.type !== 'Shebang' && ownLine(c));
        let run = [];
        const flush = () => {
          if (!run.length) return;
          const lines = run.at(-1).loc.end.line - run[0].loc.start.line + 1;
          if (lines > MAX_COMMENT_LINES) context.report({ loc: run[0].loc, messageId: 'long' });
          run = [];
        };
        for (const c of comments) {
          const prev = run.at(-1);
          const joins = prev && c.type === 'Line' && prev.type === 'Line' && c.loc.start.line === prev.loc.end.line + 1;
          if (!joins) flush();
          run.push(c);
        }
        flush();
      },
    };
  },
};

export const readable = { rules: { 'group-index': groupIndex, 'handler-lines': handlerLines, 'comment-lines': commentLines } };

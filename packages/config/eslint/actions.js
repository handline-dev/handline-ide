// How a screen answers an action (docs/design.md): a failure is a toast, a failed read is LoadFailed with Retry, and a
// button whose call takes time shows busy. These rules catch the ways around that a parser can see.

const isFile = (filename, allow) => allow.some((p) => filename.replaceAll('\\', '/').endsWith(p));

/** role="alert" only in the parts that own it (the toast, LoadFailed): a red line under a button is not a failure's place. */
export const alertRule = {
  meta: {
    type: 'problem',
    schema: [{ type: 'object', properties: { allow: { type: 'array', items: { type: 'string' } } }, additionalProperties: false }],
    messages: { alert: 'A failed action is a toast (toastFailed or useAction), a failed read is LoadFailed: no role="alert" line here.' },
  },
  create(context) {
    const allow = context.options[0]?.allow ?? [];
    if (isFile(context.filename, allow)) return {};
    return {
      JSXAttribute(node) {
        if (node.name.name !== 'role' || !node.value) return;
        const v = node.value.type === 'JSXExpressionContainer' ? node.value.expression : node.value;
        if (v.type === 'Literal' && v.value === 'alert') context.report({ node, messageId: 'alert' });
      },
    };
  },
};

const callsInside = (node) => {
  let found = false;
  const walk = (n) => {
    if (found || !n || typeof n.type !== 'string') return;
    if (n.type === 'CallExpression' || n.type === 'AwaitExpression' || n.type === 'NewExpression') {
      found = true;
      return;
    }
    for (const [k, v] of Object.entries(n)) {
      if (k === 'parent') continue;
      if (Array.isArray(v)) v.forEach(walk);
      else if (v && typeof v === 'object') walk(v);
    }
  };
  walk(node);
  return found;
};

const emptyFn = (fn) =>
  (fn?.type === 'ArrowFunctionExpression' || fn?.type === 'FunctionExpression') &&
  ((fn.body.type === 'BlockStatement' && fn.body.body.length === 0) || (fn.body.type === 'Identifier' && fn.body.name === 'undefined'));

/** A swallowed failure says why: an empty catch around a call (or `.catch(() => {})`) carries a comment with the reason. */
export const emptyCatchRule = {
  meta: {
    type: 'problem',
    schema: [],
    messages: { empty: 'A failure swallowed here says why in a comment, or goes to toastFailed: never an empty catch around a call.' },
  },
  create(context) {
    const code = context.sourceCode;
    const explained = (node) => {
      if (code.getCommentsInside(node).length) return true;
      const line = node.loc.end.line;
      return code.getAllComments().some((c) => c.loc.start.line === line || c.loc.end.line === node.loc.start.line - 1);
    };
    return {
      CatchClause(node) {
        if (node.body.body.length || explained(node.body)) return;
        if (callsInside(node.parent.block)) context.report({ node, messageId: 'empty' });
      },
      CallExpression(node) {
        const p = node.callee;
        if (p.type !== 'MemberExpression' || p.property.name !== 'catch' || !emptyFn(node.arguments[0])) return;
        if (!explained(node)) context.report({ node, messageId: 'empty' });
      },
    };
  },
};

const isGo = (c) =>
  c?.type === 'CallExpression' &&
  ((c.callee.type === 'Identifier' && c.callee.name === 'go') || (c.callee.type === 'MemberExpression' && c.callee.property.name === 'go'));

/** The root of a call chain: `a().then().finally()` is `a()`. */
const chainRoot = (c) => {
  let n = c;
  while (n?.type === 'CallExpression' && n.callee.type === 'MemberExpression' && n.callee.object.type === 'CallExpression')
    n = n.callee.object;
  return n;
};

/** The handler awaits a call outside go, or is itself a `.then` chain on one. */
const handlerAwaits = (fn) => {
  let found = false;
  const walk = (n) => {
    if (found || !n || typeof n.type !== 'string') return;
    if (n.type === 'AwaitExpression' && !isGo(chainRoot(n.argument))) {
      found = true;
      return;
    }
    if (n !== fn && /Function/.test(n.type)) return;
    for (const [k, v] of Object.entries(n)) {
      if (k === 'parent') continue;
      if (Array.isArray(v)) v.forEach(walk);
      else if (v && typeof v === 'object') walk(v);
    }
  };
  walk(fn.body);
  if (found) return true;
  const top = fn.body.type === 'UnaryExpression' && fn.body.operator === 'void' ? fn.body.argument : fn.body;
  const thens =
    top.type === 'CallExpression' && top.callee.type === 'MemberExpression' && /^(then|catch|finally)$/.test(top.callee.property.name);
  const caught = top.type === 'CallExpression' && top.callee.property?.name === 'catch' && top.arguments[0] && !emptyFn(top.arguments[0]);
  return thens && !caught && !isGo(chainRoot(top));
};

/** A click that waits on a call goes through useAction's go (src/ui/Button.tsx), which shows busy and toasts a failure; a chain that
 *  ends in its own `.catch` handler (a keyed busy, as useKeyed's) passes. */
export const asyncClickRule = {
  meta: {
    type: 'problem',
    schema: [],
    messages: { click: 'A click that waits on a call goes through useAction().go, which shows the button busy and toasts a failure.' },
  },
  create(context) {
    return {
      JSXAttribute(node) {
        if (node.name.name !== 'onClick' || node.value?.type !== 'JSXExpressionContainer') return;
        const fn = node.value.expression;
        if (fn.type !== 'ArrowFunctionExpression' && fn.type !== 'FunctionExpression') return;
        if (handlerAwaits(fn)) context.report({ node, messageId: 'click' });
      },
    };
  },
};

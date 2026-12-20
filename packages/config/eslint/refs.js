// A key reference (the contract's AccountRef, AgentRef, NodeRef, PersonRef, WorkspaceRef: a string branded __ref) is never screen text:
// a screen shows the name its resolver gives (nameOf, accountLabel, a device's name), whose parameter is the ref type.
const TEXT_ATTRS = new Set(['title', 'aria-label', 'label', 'placeholder', 'text', 'description', 'alt', 'message', 'confirmText']);
const TEXT_CALLS = new Set(['toast', 'toastFailed', 'confirm', 'prompt', 'choose', 'say']);
const TEXT_KEYS = new Set(['title', 'message', 'label', 'description', 'text', 'confirmText', 'submitText', 'placeholder']);

/** Whether type `t`, or one member of its union, carries the ref brand. */
function branded(checker, t) {
  if (t.isUnion()) return t.types.some((m) => branded(checker, m));
  return !!checker.getPropertyOfType(t, '__ref');
}

const refText = {
  meta: {
    type: 'problem',
    schema: [],
    messages: { ref: 'A key reference is not screen text: show its name (nameOf, accountLabel, the device name).' },
  },
  create(context) {
    const services = context.sourceCode.parserServices;
    if (!services?.program) return {};
    const checker = services.program.getTypeChecker();
    const isRef = (node) => branded(checker, services.getTypeAtLocation(node));
    /** Reports each part of `node` that writes a ref into the text it makes. */
    const check = (node) => {
      if (!node) return;
      switch (node.type) {
        case 'TemplateLiteral':
          return node.expressions.forEach(check);
        case 'BinaryExpression':
          if (node.operator !== '+') return;
          check(node.left);
          return check(node.right);
        case 'ConditionalExpression':
          check(node.consequent);
          return check(node.alternate);
        case 'LogicalExpression':
          return check(node.right);
        case 'ChainExpression':
        case 'TSNonNullExpression':
        case 'TSAsExpression':
          return check(node.expression);
        case 'Identifier':
        case 'MemberExpression':
        case 'CallExpression':
          if (isRef(node)) context.report({ node, messageId: 'ref' });
          return undefined;
        default:
          return undefined;
      }
    };
    const textArgs = (args) =>
      args.forEach((a) => {
        if (a.type !== 'ObjectExpression') return check(a);
        for (const p of a.properties) if (p.type === 'Property' && p.key.type === 'Identifier' && TEXT_KEYS.has(p.key.name)) check(p.value);
      });
    return {
      JSXExpressionContainer(node) {
        const parent = node.parent;
        if (parent.type === 'JSXElement' || parent.type === 'JSXFragment') return check(node.expression);
        if (parent.type === 'JSXAttribute' && TEXT_ATTRS.has(parent.name.name)) check(node.expression);
      },
      CallExpression(node) {
        const name = node.callee.type === 'Identifier' ? node.callee.name : node.callee.property?.name;
        if (TEXT_CALLS.has(name)) textArgs(node.arguments);
      },
    };
  },
};

/** The rule over every file a screen's text is written in. */
export const refs = {
  files: ['src/**/*.{ts,tsx}'],
  plugins: { refs: { rules: { text: refText } } },
  rules: { 'refs/text': 'error' },
};

// Every key the app reads goes through the shortcut table (app-core shortcuts.ts, apps/web ui/shortcut.ts). This rule refuses the ways
// around it a parser can see: a keydown or keyup listener, an onKeyDown or onKeyUp prop, and a key event's key or code compared to a
// string. Text-input owners (composer, editors, terminal, viewer, small fields) keep their own Enter and Esc: they are the allowlist.

const isFile = (filename, allow) => allow.some((p) => filename.replaceAll('\\', '/').endsWith(p));
const EVENT = /^(e|ev|evt|event|ke|key)$/;
const KEY_EVENTS = new Set(['keydown', 'keyup', 'keypress']);

const readsKey = (n) => !n.computed && ['key', 'code'].includes(n.property.name);
const ofEvent = (n) => n.object.type === 'Identifier' && EVENT.test(n.object.name);
const isKeyRead = (n) => n?.type === 'MemberExpression' && readsKey(n) && ofEvent(n);

export const keysRule = {
  meta: {
    type: 'problem',
    schema: [{ type: 'object', properties: { allow: { type: 'array', items: { type: 'string' } } }, additionalProperties: false }],
    messages: {
      keys: 'A key goes in the shortcut table and acts through useShortcut or a shortcut prop (src/ui/shortcut.ts), not its own key handler.',
    },
  },
  create(context) {
    const allow = context.options[0]?.allow ?? [];
    if (isFile(context.filename, allow)) return {};
    const report = (node) => context.report({ node, messageId: 'keys' });
    return {
      CallExpression(node) {
        const c = node.callee;
        const name = c.type === 'MemberExpression' ? c.property.name : c.type === 'Identifier' ? c.name : '';
        const first = node.arguments[0];
        if (name === 'addEventListener' && first?.type === 'Literal' && KEY_EVENTS.has(first.value)) report(node);
      },
      JSXAttribute(node) {
        if (['onKeyDown', 'onKeyUp', 'onKeyDownCapture', 'onKeyUpCapture'].includes(node.name.name)) report(node);
      },
      BinaryExpression(node) {
        if (!['===', '!==', '==', '!='].includes(node.operator)) return;
        const lit = (n) => n.type === 'Literal' && typeof n.value === 'string';
        if ((isKeyRead(node.left) && lit(node.right)) || (isKeyRead(node.right) && lit(node.left))) report(node);
      },
      SwitchStatement(node) {
        if (isKeyRead(node.discriminant)) report(node);
      },
    };
  },
};

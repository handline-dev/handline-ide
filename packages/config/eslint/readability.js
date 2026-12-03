// Readability selectors for no-restricted-syntax; a package that sets its own list spreads these in.
// assert.equal(x, true) states an expected value, not a flag, so it passes.
const CALL = ":matches(CallExpression, NewExpression)[arguments.length>1]:not([callee.object.name='assert'])";

export const READABILITY = [
  {
    selector: `${CALL} > Literal[raw=/^(true|false)$/]`,
    message: 'Name a boolean argument: pass an options object or a named const.',
  },
  {
    selector: 'CallExpression > CallExpression.arguments:matches([callee.name=/^use[A-Z]/], [callee.property.name=/^use[A-Z]/])',
    message: 'Call a hook on its own line: put its result in a named const first.',
  },
];

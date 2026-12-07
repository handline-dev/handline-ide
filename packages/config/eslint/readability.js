// Readability selectors for no-restricted-syntax; a package that sets its own list spreads these in.
// assert.equal(x, true) states an expected value, not a flag, so it passes.
const CALL = ":matches(CallExpression, NewExpression)[arguments.length>1]:not([callee.object.name='assert'])";

// A call with no arguments reads as a value; a test's expect/assert wraps the value it checks, and a Math clamp reads as one idiom: neither counts as a level.
const NEST_OUTER =
  "CallExpression:not([callee.name='expect']):not([callee.object.name=/^(assert|Math)$/]):not([callee.object.callee.name='expect'])";

const HOOK = 'CallExpression:matches([callee.name=/^use[A-Z]/], [callee.property.name=/^use[A-Z]/])';
const TS_WRAP = ':matches(TSNonNullExpression, TSAsExpression, TSSatisfiesExpression)';

export const READABILITY = [
  {
    selector: `${CALL} > Literal[raw=/^(true|false)$/]`,
    message: 'Name a boolean argument: pass an options object or a named const.',
  },
  {
    selector: 'CallExpression > CallExpression.arguments:matches([callee.name=/^use[A-Z]/], [callee.property.name=/^use[A-Z]/])',
    message: 'Call a hook on its own line: put its result in a named const first.',
  },
  // React Compiler 1.0 keeps an array holding a bare useRef from the first render and skips the call after, shifting every hook below
  // it; a ref given straight to an element's ref is cached the same way.
  {
    selector: `ArrayExpression > ${HOOK}, ArrayExpression > ${TS_WRAP} > ${HOOK}, JSXExpressionContainer > ${HOOK}`,
    message: 'Call a hook on its own line, not inside an array or a JSX attribute.',
  },
  {
    selector: `${NEST_OUTER} > CallExpression.arguments > CallExpression.arguments[arguments.length>0]`,
    message: 'Calls nest at most two deep: name the middle value.',
  },
  {
    selector: 'LogicalExpression > LogicalExpression.left > LogicalExpression.left > LogicalExpression.left',
    message: 'Five or more conditions in one chain: name the parts as booleans or move them into a helper.',
  },
  // An else-chain `a ? x : b ? y : z` reads as a ladder; a ternary in the test or the then-branch does not.
  {
    selector: 'ConditionalExpression > ConditionalExpression.test, ConditionalExpression > ConditionalExpression.consequent',
    message: 'A ternary inside the test or the then-branch of another: use an else-chain, a named value or a helper.',
  },
];

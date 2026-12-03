import { copyRule, react, READABILITY, RELATIVE_CALL, test } from '@handline/config/eslint';

// Colors come only from the theme roles in src/styles.css. Tailwind no longer has a palette, so a
// palette class silently draws nothing; these rules turn that and every other way in into an error.
const colorLiteral = String.raw`(#[0-9a-fA-F]{3,8}\b|\b(rgba?|hsla?|oklch|oklab|lab|lch|color)\()`;
const paletteClass = String.raw`\b(bg|text|border|ring|outline|fill|stroke|from|via|to|divide|shadow|accent|caret|decoration|placeholder)-(\[|(slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|black|white)\b)`;
// Any arbitrary value (w-[13px], text-[15px], rounded-[3px]) steps outside the tokens. State variants
// (data-[open]:, aria-[...]:) select, they set no value, so they stay allowed.
const arbitraryValue = String.raw`(^|\s|:)-?(?!(group-|peer-)?(data|aria|has|supports|not|in)-\[)[a-z][\w-]*-\[`;
const message = 'Use a design token from src/styles.css (color role, text-*, rounded-*) or a component in src/ui.';
// An element that opens a tab takes its click, drag and right-click from useOpenable (src/layout/openable.tsx), so every one of them
// opens the same ways. This catches the usual slip, openTab or startTabDrag called in an element's own handler.
const openable = 'Spread useOpenable(opens) from src/layout/openable.tsx on it instead.';
const onHandler = 'JSXAttribute[name.name=/^on(Click|AuxClick|KeyDown|DragStart|ContextMenu)$/]';
// useOpenTab outside src/layout opens with no gesture of its own: only an opener with no click (a command, a call's answer) may, and says why.
const openTabCall = {
  selector: "CallExpression[callee.name='useOpenTab']",
  message: 'Open through useOpenable (src/layout/openable.tsx); an opener with no click says why on an eslint-disable line.',
};
const openOutsideOpenable = [
  { selector: `${onHandler} CallExpression[callee.name='openTab']`, message: openable },
  { selector: `${onHandler} CallExpression[callee.name='startTabDrag']`, message: openable },
];
// Stored text shown on one line goes through previewText (usePreview in src/ui/refs.tsx), which also writes <@key> as names; these two alone leave them raw.
const rawPreview = {
  selector: 'CallExpression[callee.name=/^(withoutMarks|plainLine)$/]',
  message: 'Show stored text through usePreview (src/ui/refs.tsx) or Markdown, which write <@key> as names.',
};
const rules = (layout) => ({
  files: layout ? ['src/layout/**/*.{ts,tsx}'] : ['src/**/*.{ts,tsx}'],
  ...(layout ? {} : { ignores: ['src/layout/**'] }),
  rules: {
    'no-restricted-syntax': [
      'error',
      RELATIVE_CALL,
      ...READABILITY,
      ...openOutsideOpenable,
      ...(layout ? [] : [openTabCall]),
      rawPreview,
      // An expand button keeps its place when what it opens grows: it spreads useKeepPlace's keep (src/ui/Disclosure.tsx). A role (a
      // combobox's list) is not content opened in place.
      {
        selector:
          "JSXOpeningElement:has(> JSXAttribute[name.name='aria-expanded']):not(:has(> JSXSpreadAttribute[argument.name='keep'])):not(:has(> JSXAttribute[name.name='role']))",
        message: 'An expand button spreads {...keep} from useKeepPlace, or is Disclosure (src/ui/Disclosure.tsx).',
      },
      ...[colorLiteral, paletteClass, arbitraryValue].flatMap((re) => [
        { selector: `Literal[value=/${re}/]`, message },
        { selector: `TemplateElement[value.raw=/${re}/]`, message },
      ]),
    ],
  },
});

// Screen text is a label, never a sentence (docs/copy.md); the strings that already are one are listed in the config package's copy-baseline.json.
const copy = { files: ['src/**/*.tsx'], plugins: { handline: { rules: { copy: copyRule } } }, rules: { 'handline/copy': 'error' } };

export default [...react(import.meta.dirname), rules(false), rules(true), copy, ...test];

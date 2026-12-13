import { react } from '@handline/config/eslint';

// Colours, spaces and radii come from @handline/tokens as CSS variables (src/styles.css); none is written in code.
const colorLiteral = String.raw`(#[0-9a-fA-F]{3,8}\b|\b(rgba?|hsla?|oklch|oklab|lab|lch|color)\()`;
const message = 'Use a token variable from @handline/tokens in src/styles.css.';

export default [
  ...react(import.meta.dirname),
  {
    files: ['src/**/*.{ts,tsx}'],
    rules: {
      'no-restricted-syntax': [
        'error',
        { selector: `Literal[value=/${colorLiteral}/]`, message },
        { selector: `TemplateElement[value.raw=/${colorLiteral}/]`, message },
      ],
    },
  },
];

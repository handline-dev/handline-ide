import { base, copy, test } from '@handline/config/eslint';
export default [...base(import.meta.dirname), copy, ...test];

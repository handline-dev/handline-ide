// An effort level as the screen says it: the vendors' `xhigh` is "extra high"; the others read as they are.

/** The value, or words holding one (`opus xhigh`), as a person says it. */
export const effortWord = (v: string): string => v.replace(/\bxhigh\b/g, 'extra high');

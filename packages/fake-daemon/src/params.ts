// A call's params checked against the method's params in contract/spec, before any handler runs: what the spec says of a param (required, type, enum, bounds, items) is refused here once, as bad_request with the param's name.
import accounts from '@handline/contract/spec/accounts.json' with { type: 'json' };
import agents from '@handline/contract/spec/agents.json' with { type: 'json' };
import chat from '@handline/contract/spec/chat.json' with { type: 'json' };
import chats from '@handline/contract/spec/chats.json' with { type: 'json' };
import core from '@handline/contract/spec/core.json' with { type: 'json' };
import coreSettings from '@handline/contract/spec/core.settings.json' with { type: 'json' };
import devices from '@handline/contract/spec/devices.json' with { type: 'json' };
import office from '@handline/contract/spec/office.json' with { type: 'json' };
import repos from '@handline/contract/spec/repos.json' with { type: 'json' };
import screen from '@handline/contract/spec/screen.json' with { type: 'json' };
import tasks from '@handline/contract/spec/tasks.json' with { type: 'json' };
import team from '@handline/contract/spec/team.json' with { type: 'json' };
import terminal from '@handline/contract/spec/terminal.json' with { type: 'json' };
import webtab from '@handline/contract/spec/webtab.json' with { type: 'json' };
import { invalidParams } from '#src/errors.ts';
import { checkRules } from '#src/params-rules.ts';

type Schema = Record<string, unknown>;
interface Param {
  name: string;
  required?: boolean;
  schema: Schema;
}

/** Every file of contract/spec: a test holds this list to the folder. */
export const SPEC_FILES = {
  accounts,
  agents,
  chat,
  chats,
  core,
  'core.settings': coreSettings,
  devices,
  office,
  repos,
  screen,
  tasks,
  team,
  terminal,
  webtab,
};

let loaded: { methods: Map<string, Param[]>; schemas: Record<string, Schema> } | undefined;
function spec() {
  if (loaded) return loaded;
  const methods = new Map<string, Param[]>();
  const schemas: Record<string, Schema> = {};
  for (const part of Object.values(SPEC_FILES) as unknown as Part[]) {
    for (const m of part.methods ?? []) methods.set(m.name, m.params);
    Object.assign(schemas, part.components?.schemas);
  }
  loaded = { methods, schemas };
  return loaded;
}

interface Part {
  methods?: { name: string; params: Param[] }[];
  components?: { schemas?: Record<string, Schema> };
}

const TYPES: Record<string, (v: unknown) => boolean> = {
  string: (v) => typeof v === 'string',
  integer: Number.isInteger,
  number: (v) => typeof v === 'number' && Number.isFinite(v),
  boolean: (v) => typeof v === 'boolean',
  array: Array.isArray,
  object: (v) => typeof v === 'object' && v !== null && !Array.isArray(v),
  null: (v) => v === null,
};

/** Why `value` is not what `schema` describes, or null. */
function broken(schema: Schema, value: unknown): string | null {
  const ref = schema.$ref;
  if (typeof ref === 'string') {
    const name = ref.slice(ref.lastIndexOf('/') + 1);
    // A writer lowercases the tags it is given, so the form is held to what that gives.
    const text = name === 'Tag' && typeof value === 'string' ? value.toLowerCase() : value;
    const target = spec().schemas[name];
    return target ? broken(target, text) : null;
  }
  const options = schema.oneOf as Schema[] | undefined;
  if (options) return options.some((o) => broken(o, value) === null) ? null : 'is not one of the forms it takes';
  const type = schema.type;
  const types = typeof type === 'string' ? [type] : Array.isArray(type) ? (type as string[]) : [];
  if (types.length && !types.some((t) => TYPES[t]?.(value))) return `is not ${types.join(' or ')}`;
  return bounds(schema, value);
}

function bounds(schema: Schema, value: unknown): string | null {
  const enumeration = schema.enum as unknown[] | undefined;
  if (enumeration && !enumeration.includes(value)) return `is one of ${enumeration.join(', ')}`;
  if (typeof value === 'number') {
    if (typeof schema.minimum === 'number' && value < schema.minimum) return `is at least ${schema.minimum}`;
    if (typeof schema.maximum === 'number' && value > schema.maximum) return `is at most ${schema.maximum}`;
  }
  if (typeof value === 'string') {
    if (typeof schema.minLength === 'number' && value.length < schema.minLength) return `is at least ${schema.minLength} characters`;
    if (typeof schema.maxLength === 'number' && value.length > schema.maxLength) return `is at most ${schema.maxLength} characters`;
    if (typeof schema.pattern === 'string' && !new RegExp(schema.pattern).test(value)) return 'does not have the form it takes';
  }
  if (Array.isArray(value)) {
    if (typeof schema.minItems === 'number' && value.length < schema.minItems) return `has at least ${schema.minItems} items`;
    if (typeof schema.maxItems === 'number' && value.length > schema.maxItems) return `has at most ${schema.maxItems} items`;
    const item = schema.items as Schema | undefined;
    for (const each of item ? value : []) {
      const why = broken(item!, each);
      if (why) return `has an item that ${why}`;
    }
  }
  return null;
}

/** Throws bad_request (-32602) naming the first param the method's params in the spec refuse (a null passes); a method the spec does not list is not checked. */
export function checkParams(method: string, p: Record<string, unknown>): void {
  for (const param of spec().methods.get(method) ?? []) {
    const value = p[param.name];
    // A null is what the daemon takes for "none" or "clear" (a workspace, a rule's value): given, so not missing, and not checked.
    if (value === null) continue;
    if (value === undefined) {
      if (param.required) throw invalidParams(`${param.name} is needed`, param.name);
      continue;
    }
    const why = broken(param.schema, value);
    if (why) throw invalidParams(`${param.name} ${why}`, param.name);
  }
  checkRules(method, p);
}

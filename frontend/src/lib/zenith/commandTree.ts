// The command tree Z-LK exports (CommandTreeExporter.java): every ZenithProxy command,
// including other plugins' ones, as brigadier literals and typed arguments.

export type ArgKind =
  | 'toggle'
  | 'bool'
  | 'integer'
  | 'number'
  | 'word'
  | 'phrase'
  | 'greedy'
  | 'enum'
  | 'custom';

export interface ArgType {
  type: ArgKind;
  min?: number;
  max?: number;
  values?: string[];
  examples?: string[];
  class?: string;
}

export interface TreeNode {
  kind: 'literal' | 'argument';
  name: string;
  type?: ArgType;
  executable: boolean;
  redirect?: boolean;
  children: TreeNode[];
}

export interface TreeCommand {
  name: string;
  category: string;
  description: string;
  usage: string[];
  aliases: string[];
  executable: boolean;
  children: TreeNode[];
}

export interface CommandTree {
  commands: TreeCommand[];
  hash: string;
}

export type Token =
  | { kind: 'literal'; name: string }
  | { kind: 'argument'; name: string; type: ArgType };

/** One executable form of a command, e.g. `autoReconnect delay <seconds>`. */
export interface Variant {
  command: string;
  tokens: Token[];
  key: string;
  label: string;
}

export type ArgValue = string | number | boolean | null | undefined;

const DEFAULT_VARIANT_LIMIT = 400;

function tokenLabel(tok: Token): string {
  return tok.kind === 'literal' ? tok.name : `<${tok.name}>`;
}

function makeVariant(command: string, tokens: Token[]): Variant {
  const label = [command, ...tokens.map(tokenLabel)].join(' ');
  return { command, tokens, key: label, label };
}

function asToken(node: TreeNode): Token {
  if (node.kind === 'literal') return { kind: 'literal', name: node.name };
  return { kind: 'argument', name: node.name, type: node.type ?? { type: 'custom' } };
}

/**
 * Lists every executable path of a command, depth first, in the order the plugin sent them.
 * Redirect nodes (brigadier forks back to the root) end the walk, as Discord shows them.
 */
export function variantsOf(cmd: TreeCommand, limit = DEFAULT_VARIANT_LIMIT): Variant[] {
  const out: Variant[] = [];
  if (cmd.executable) out.push(makeVariant(cmd.name, []));
  const walk = (nodes: TreeNode[], path: Token[]) => {
    for (const node of nodes) {
      if (out.length >= limit) return;
      const next = [...path, asToken(node)];
      if (node.executable) out.push(makeVariant(cmd.name, next));
      if (!node.redirect && node.children?.length) walk(node.children, next);
    }
  };
  walk(cmd.children ?? [], []);
  return out;
}

/** Finds the command a typed name or alias refers to (case-insensitive, like ZenithProxy). */
export function findCommand(tree: CommandTree | undefined, name: string): TreeCommand | undefined {
  if (!tree) return undefined;
  const wanted = name.trim().replace(/^\./, '').toLowerCase();
  return tree.commands.find(
    (c) => c.name.toLowerCase() === wanted || c.aliases?.some((a) => a.toLowerCase() === wanted),
  );
}

export function categoriesOf(tree: CommandTree | undefined): string[] {
  if (!tree) return [];
  return [...new Set(tree.commands.map((c) => c.category))].sort();
}

/** Returns an i18n key describing why the value is not valid for the argument, or null. */
export function validateArg(type: ArgType, value: ArgValue): string | null {
  const empty = value === undefined || value === null || value === '';
  if (empty) return 'pages.zenith.errors.required';
  switch (type.type) {
    case 'integer':
    case 'number': {
      const n = typeof value === 'number' ? value : Number(value);
      if (!Number.isFinite(n)) return 'pages.zenith.errors.number';
      if (type.type === 'integer' && !Number.isInteger(n)) return 'pages.zenith.errors.integer';
      if (type.min !== undefined && n < type.min) return 'pages.zenith.errors.min';
      if (type.max !== undefined && n > type.max) return 'pages.zenith.errors.max';
      return null;
    }
    case 'word':
      return /\s/.test(String(value)) ? 'pages.zenith.errors.word' : null;
    case 'enum':
      return type.values && !type.values.includes(String(value)) ? 'pages.zenith.errors.enum' : null;
    default:
      return null;
  }
}

function quotePhrase(raw: string): string {
  if (raw !== '' && /^[0-9A-Za-z_\-.+]+$/.test(raw)) return raw;
  return `"${raw.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}"`;
}

export function formatArg(type: ArgType, value: ArgValue): string {
  switch (type.type) {
    case 'toggle':
      return value === true || value === 'on' ? 'on' : 'off';
    case 'bool':
      return value === true || value === 'true' ? 'true' : 'false';
    case 'phrase':
      return quotePhrase(String(value ?? ''));
    default:
      return String(value ?? '').trim();
  }
}

/** Builds the command line (without the leading dot) for a variant and its argument values. */
export function buildLine(variant: Variant, values: Record<number, ArgValue>): string {
  const parts = [variant.command];
  variant.tokens.forEach((tok, i) => {
    parts.push(tok.kind === 'literal' ? tok.name : formatArg(tok.type, values[i]));
  });
  return parts.join(' ');
}

/** Validates all arguments of a variant; returns the index → i18n error key of each bad one. */
export function validateVariant(
  variant: Variant,
  values: Record<number, ArgValue>,
): Record<number, string> {
  const errors: Record<number, string> = {};
  variant.tokens.forEach((tok, i) => {
    if (tok.kind !== 'argument') return;
    if (tok.type.type === 'toggle' || tok.type.type === 'bool') return;
    const err = validateArg(tok.type, values[i]);
    if (err) errors[i] = err;
  });
  return errors;
}

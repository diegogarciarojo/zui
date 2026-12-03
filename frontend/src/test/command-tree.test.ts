import { describe, expect, it } from 'vitest';

import {
  buildLine,
  findCommand,
  validateVariant,
  variantsOf,
  type CommandTree,
  type TreeCommand,
} from '@/lib/zenith/commandTree';

// Shaped like ZenithProxy's `autoReconnect` as CommandTreeExporter.java exports it.
const autoReconnect: TreeCommand = {
  name: 'autoReconnect',
  category: 'MODULE',
  description: 'Reconnects after a disconnect',
  usage: ['on/off', 'delay <seconds>'],
  aliases: ['ar'],
  executable: true,
  children: [
    {
      kind: 'argument',
      name: 'toggle',
      type: { type: 'toggle' },
      executable: true,
      children: [],
    },
    {
      kind: 'literal',
      name: 'delay',
      executable: false,
      children: [
        {
          kind: 'argument',
          name: 'seconds',
          type: { type: 'integer', min: 0, max: 1000 },
          executable: true,
          children: [],
        },
      ],
    },
    {
      kind: 'literal',
      name: 'say',
      executable: false,
      children: [
        {
          kind: 'argument',
          name: 'message',
          type: { type: 'phrase' },
          executable: true,
          redirect: true,
          children: [{ kind: 'literal', name: 'never', executable: true, children: [] }],
        },
      ],
    },
  ],
};

describe('variantsOf', () => {
  it('lists only executable paths and stops at redirects', () => {
    expect(variantsOf(autoReconnect).map((v) => v.label)).toEqual([
      'autoReconnect',
      'autoReconnect <toggle>',
      'autoReconnect delay <seconds>',
      'autoReconnect say <message>',
    ]);
  });

  it('caps runaway trees', () => {
    expect(variantsOf(autoReconnect, 2)).toHaveLength(2);
  });
});

describe('buildLine', () => {
  const [, toggle, delay, say] = variantsOf(autoReconnect);

  it('writes toggles as on/off', () => {
    expect(buildLine(toggle, { 0: true })).toBe('autoReconnect on');
    expect(buildLine(toggle, { 0: false })).toBe('autoReconnect off');
  });

  it('keeps literals and numbers in place', () => {
    expect(buildLine(delay, { 1: 30 })).toBe('autoReconnect delay 30');
  });

  it('quotes phrases with spaces and escapes quotes', () => {
    expect(buildLine(say, { 1: 'hola "mundo"' })).toBe('autoReconnect say "hola \\"mundo\\""');
    expect(buildLine(say, { 1: 'simple' })).toBe('autoReconnect say simple');
  });
});

describe('validateVariant', () => {
  const delay = variantsOf(autoReconnect)[2];

  it('enforces the brigadier bounds the plugin exported', () => {
    expect(validateVariant(delay, { 1: 5000 })).toEqual({ 1: 'pages.zenith.errors.max' });
    expect(validateVariant(delay, { 1: 2.5 })).toEqual({ 1: 'pages.zenith.errors.integer' });
    expect(validateVariant(delay, {})).toEqual({ 1: 'pages.zenith.errors.required' });
    expect(validateVariant(delay, { 1: 10 })).toEqual({});
  });
});

describe('findCommand', () => {
  const tree: CommandTree = { commands: [autoReconnect], hash: 'x' };

  it('matches names and aliases case-insensitively, with or without the dot', () => {
    expect(findCommand(tree, '.AR')?.name).toBe('autoReconnect');
    expect(findCommand(tree, 'autoreconnect')?.name).toBe('autoReconnect');
    expect(findCommand(tree, 'nope')).toBeUndefined();
  });
});

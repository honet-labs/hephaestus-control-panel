import { describe, expect, it } from 'vitest';
import { parseBytesString, shardBadgeLabel, shardColorClass } from './openSearchShards';

describe('parseBytesString', () => {
  it('reads the units _cat prints', () => {
    expect(parseBytesString('1.5gb')).toBe(1.5 * 1024 ** 3);
    expect(parseBytesString('512kb')).toBe(512 * 1024);
    expect(parseBytesString('300b')).toBe(300);
    expect(parseBytesString('2t')).toBe(2 * 1024 ** 4);
  });

  it('passes numbers through and rejects junk', () => {
    expect(parseBytesString(42)).toBe(42);
    expect(parseBytesString('n/a')).toBe(0);
    expect(parseBytesString(null)).toBe(0);
    expect(parseBytesString(undefined)).toBe(0);
  });
});

describe('shardBadgeLabel', () => {
  it('labels transient states', () => {
    expect(shardBadgeLabel({ state: 'INITIALIZING', shard: 2 })).toBe('I2');
    expect(shardBadgeLabel({ state: 'RELOCATING', shard: 0 })).toBe('M0');
    expect(shardBadgeLabel({ state: 'UNASSIGNED', shard: 1 })).toBe('U1');
  });

  it('labels primary and replica shards', () => {
    expect(shardBadgeLabel({ shard: 3, prirep: 'p' })).toBe('P3');
    expect(shardBadgeLabel({ shard: 3, prirep: 'r' })).toBe('R3');
    expect(shardBadgeLabel({ shard: 3, type: 'Primary' })).toBe('P3');
    expect(shardBadgeLabel({})).toBe('S');
  });
});

describe('shardColorClass', () => {
  it('gives each state its own normal, highlighted and dimmed class', () => {
    const primary = shardColorClass({ prirep: 'p' });
    expect(primary).toContain('text-[#4ade80]');
    expect(shardColorClass({ prirep: 'p' }, true)).toContain('bg-[#10b981]');
    expect(shardColorClass({ prirep: 'p' }, false, true)).toContain('/25');
  });

  it('prefers the transient state over prirep', () => {
    expect(shardColorClass({ state: 'UNASSIGNED', prirep: 'p' })).toContain('text-[#f87171]');
  });
});

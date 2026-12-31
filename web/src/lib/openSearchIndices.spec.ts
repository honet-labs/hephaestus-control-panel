import { describe, expect, it } from 'vitest';
import { indicesCsv, selectIndices, sortIndices } from './openSearchIndices';

const rows = [
  { index: 'b-logs', health: 'green', 'store.size': '2gb', 'docs.count': '10' },
  { index: 'a-logs', health: 'red', 'store.size': '1gb', 'docs.count': '30' },
  { index: 'c-logs', health: 'yellow', 'store.size': '512mb', 'docs.count': '20' },
];

const names = (list: { index?: string; name?: string }[]) => list.map((r) => r.index || r.name);

describe('sortIndices', () => {
  it('leaves the order alone for the default key', () => {
    expect(names(sortIndices(rows, 'default', 'asc'))).toEqual(['b-logs', 'a-logs', 'c-logs']);
  });

  it('sorts byte strings, not their text', () => {
    expect(names(sortIndices(rows, 'storeSize', 'asc'))).toEqual(['c-logs', 'a-logs', 'b-logs']);
  });

  it('sorts by name in both directions', () => {
    expect(names(sortIndices(rows, 'name', 'asc'))).toEqual(['a-logs', 'b-logs', 'c-logs']);
    expect(names(sortIndices(rows, 'name', 'desc'))).toEqual(['c-logs', 'b-logs', 'a-logs']);
  });

  it('does not reorder the input', () => {
    const input = rows.slice();
    sortIndices(input, 'docs', 'desc');
    expect(names(input)).toEqual(['b-logs', 'a-logs', 'c-logs']);
  });
});

describe('selectIndices', () => {
  const base: Parameters<typeof selectIndices>[1] = { healthFilter: 'all', sortKey: 'default', sortOrder: 'desc' };

  it('keeps yellow and red under the unhealthy filter', () => {
    expect(names(selectIndices(rows, { ...base, healthFilter: 'unhealthy' }))).toEqual(['a-logs', 'c-logs']);
  });

  it('keeps only green under the green filter', () => {
    expect(names(selectIndices(rows, { ...base, healthFilter: 'green' }))).toEqual(['b-logs']);
  });

  it('matches the search case insensitively', () => {
    expect(names(selectIndices(rows, { ...base, search: 'A-L' }))).toEqual(['a-logs']);
  });

  it('filters before sorting', () => {
    const list = selectIndices(rows, { healthFilter: 'unhealthy', sortKey: 'docs', sortOrder: 'desc' });
    expect(names(list)).toEqual(['a-logs', 'c-logs']);
  });
});

describe('indicesCsv', () => {
  it('writes a header and one escaped row per index', () => {
    const csv = indicesCsv([{ index: 'a"b', health: 'green', uuid: null }]);
    const [header, row] = csv.split('\r\n');
    expect(header.startsWith('Health,Status,Index')).toBe(true);
    expect(row).toContain('"a""b"');
    expect(row).toContain('""');
    expect(row).toContain('"0b"');
  });
});

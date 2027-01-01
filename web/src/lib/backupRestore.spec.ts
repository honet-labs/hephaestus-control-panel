import { describe, expect, it } from 'vitest';
import { parseRestoreEnv, parseRestorePorts, pickRestoreConnectionId } from './backupRestore';

describe('parseRestorePorts', () => {
  it('returns nothing for empty input', () => {
    expect(parseRestorePorts(undefined)).toEqual([]);
    expect(parseRestorePorts([])).toEqual([]);
    expect(parseRestorePorts({})).toEqual([]);
  });

  it('reads objects with either key shape', () => {
    expect(parseRestorePorts([{ hostPort: 8080, containerPort: 80 }])).toEqual([{ host: '8080', container: '80' }]);
    expect(parseRestorePorts([{ host: '127.0.0.1:5432', container: '5432' }])).toEqual([
      { host: '127.0.0.1:5432', container: '5432' },
    ]);
    expect(parseRestorePorts([{ hostPort: 0 }])).toEqual([]);
  });

  it('reads "host:container" strings and skips malformed ones', () => {
    expect(parseRestorePorts(['8080:80', 'bad', 'a:b:c'])).toEqual([{ host: '8080', container: '80' }]);
  });

  it('uses portBindings only when ports is not a list', () => {
    expect(parseRestorePorts(undefined, { '80/tcp': '8080' })).toEqual([{ host: '8080', container: '80/tcp' }]);
    expect(parseRestorePorts([], { '80/tcp': '8080' })).toEqual([]);
  });
});

describe('parseRestoreEnv', () => {
  it('returns nothing for empty input', () => {
    expect(parseRestoreEnv(undefined)).toEqual([]);
    expect(parseRestoreEnv([])).toEqual([]);
  });

  it('reads objects and splits KEY=value strings', () => {
    expect(parseRestoreEnv([{ key: 'A', value: 1 }])).toEqual([{ key: 'A', value: '1' }]);
    expect(parseRestoreEnv(['A=1', 'B=', 'C'])).toEqual([
      { key: 'A', value: '1' },
      { key: 'B', value: '' },
      { key: 'C', value: '' },
    ]);
  });

  it('keeps everything after the first equals sign', () => {
    expect(parseRestoreEnv(['DSN=postgres://u:p@h/db'])).toEqual([{ key: 'DSN', value: 'postgres://u:p@h/db' }]);
  });

  it('skips object entries without a key', () => {
    expect(parseRestoreEnv([{ value: 'orphan' }])).toEqual([]);
  });
});

describe('pickRestoreConnectionId', () => {
  const connections = [{ id: 'a' }, { id: 'b' }, { id: 'c', isDefault: true }];

  it('keeps the source connection when it still exists', () => {
    expect(pickRestoreConnectionId({ sourceConnectionId: 'b' }, connections)).toBe('b');
  });

  it('accepts the legacy capitalised id', () => {
    expect(pickRestoreConnectionId({ sourceConnectionID: 'a' }, connections)).toBe('a');
  });

  it('falls back to the default connection, then the first one', () => {
    expect(pickRestoreConnectionId({ sourceConnectionId: 'gone' }, connections)).toBe('c');
    expect(pickRestoreConnectionId({}, [{ id: 'a' }, { id: 'b' }])).toBe('a');
  });

  it('returns empty when there are no connections', () => {
    expect(pickRestoreConnectionId({ sourceConnectionId: 'a' }, [])).toBe('');
    expect(pickRestoreConnectionId(null, [])).toBe('');
  });
});

import { describe, expect, it } from 'vitest';
import { parseSessionsState, serializeSessionsState } from './remoteSessions';

const session = (hostId: string, extra: Record<string, unknown> = {}) => ({
  host: { id: hostId },
  activeView: 'terminal',
  ...extra,
});

describe('serializeSessionsState', () => {
  it('keeps only what a reload needs', () => {
    const raw = serializeSessionsState(
      [session('sshc-1', { displayName: 'web-1', groupId: 'g1' })],
      [{ id: 'g1', name: 'Prod' }],
      0,
    );
    expect(JSON.parse(raw)).toEqual({
      sessions: [{ hostId: 'sshc-1', displayName: 'web-1', activeView: 'terminal', groupId: 'g1' }],
      groups: [{ id: 'g1', name: 'Prod' }],
      activeSessionIndex: 0,
    });
  });
});

describe('parseSessionsState', () => {
  it('round-trips', () => {
    const raw = serializeSessionsState([session('sshc-1')], [], 0);
    expect(parseSessionsState(raw)).toEqual({
      sessions: [{ hostId: 'sshc-1', displayName: '', activeView: 'terminal', groupId: undefined }],
      groups: [],
      activeSessionIndex: 0,
    });
  });

  it('drops duplicates and fills defaults', () => {
    const parsed = parseSessionsState(
      JSON.stringify({ sessions: [{ hostId: 'a' }, { hostId: 'a' }, {}, { hostId: 'b', activeView: 'sftp' }] }),
    );
    expect(parsed?.sessions.map((s) => s.hostId)).toEqual(['a', 'b']);
    expect(parsed?.sessions[0].activeView).toBe('terminal');
    expect(parsed?.sessions[1].activeView).toBe('sftp');
  });

  it('clamps the active index to the stored list', () => {
    const parsed = parseSessionsState(JSON.stringify({ sessions: [{ hostId: 'a' }], activeSessionIndex: 5 }));
    expect(parsed?.activeSessionIndex).toBe(-1);
  });

  it('returns null for missing or broken storage', () => {
    expect(parseSessionsState(null)).toBeNull();
    expect(parseSessionsState('not json')).toBeNull();
    expect(parseSessionsState('null')).toBeNull();
  });
});

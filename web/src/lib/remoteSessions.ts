// The open remote sessions and the tab groups are restored after a reload, so
// the stored shape is parsed here instead of inline in the RemoteHostView.

const STORAGE_KEY = 'hcp_remote_sessions_state';

export interface StoredSession {
  hostId: string;
  displayName: string;
  activeView: string;
  groupId?: string;
}

export interface StoredSessionsState {
  sessions: StoredSession[];
  groups: unknown[];
  activeSessionIndex: number;
}

export interface SessionLike {
  host: { id: string };
  displayName?: string;
  activeView: string;
  groupId?: string;
}

export const serializeSessionsState = (
  sessions: SessionLike[],
  groups: unknown[],
  activeSessionIndex: number,
): string =>
  JSON.stringify({
    sessions: sessions.map((s) => ({
      hostId: s.host.id,
      displayName: s.displayName,
      activeView: s.activeView || 'terminal',
      groupId: s.groupId,
    })),
    groups,
    activeSessionIndex,
  });

// Returns null when nothing usable was stored. Duplicate hosts are dropped
// (older versions could write the same host twice) and the active index is
// clamped to the surviving list.
export const parseSessionsState = (raw: string | null, sessionCount = Infinity): StoredSessionsState | null => {
  if (!raw) return null;
  let parsed: any;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }
  if (!parsed || typeof parsed !== 'object') return null;

  const groups = Array.isArray(parsed.groups) ? parsed.groups : [];
  const sessions: StoredSession[] = [];
  const seen = new Set<string>();
  for (const entry of Array.isArray(parsed.sessions) ? parsed.sessions : []) {
    const hostId = typeof entry?.hostId === 'string' ? entry.hostId : '';
    if (!hostId || seen.has(hostId)) continue;
    seen.add(hostId);
    sessions.push({
      hostId,
      displayName: typeof entry.displayName === 'string' ? entry.displayName : '',
      activeView: typeof entry.activeView === 'string' && entry.activeView ? entry.activeView : 'terminal',
      groupId: typeof entry.groupId === 'string' ? entry.groupId : undefined,
    });
  }

  let activeSessionIndex = typeof parsed.activeSessionIndex === 'number' ? parsed.activeSessionIndex : -1;
  const limit = Math.min(sessions.length, sessionCount);
  if (activeSessionIndex < -1 || activeSessionIndex >= limit) activeSessionIndex = -1;

  return { sessions, groups, activeSessionIndex };
};

export const sessionsStorageKey = STORAGE_KEY;

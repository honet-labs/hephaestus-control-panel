/** A tab session only needs its group to be clustered; the rest stays in the view. */
export interface ClusterableSession {
  groupId?: string | null;
}

export type TabCluster<S, G> =
  | { type: 'group'; group: G; sessions: { session: S; globalIndex: number }[] }
  | { type: 'ungrouped'; session: S; globalIndex: number };

// Tabs render as one cluster per group, in the order the first member appears, so
// a group never splits when its sessions are not adjacent.
export function groupTabClusters<S extends ClusterableSession, G extends { id: string }>(
  sessions: S[],
  groups: G[],
): TabCluster<S, G>[] {
  const clusters: TabCluster<S, G>[] = [];
  const seen = new Set<string>();

  sessions.forEach((session, globalIndex) => {
    if (!session.groupId) {
      clusters.push({ type: 'ungrouped', session, globalIndex });
      return;
    }
    if (seen.has(session.groupId)) return;
    const group = groups.find((g) => g.id === session.groupId);
    if (!group) {
      clusters.push({ type: 'ungrouped', session, globalIndex });
      return;
    }
    seen.add(group.id);
    clusters.push({
      type: 'group',
      group,
      sessions: sessions
        .map((s, i) => ({ session: s, globalIndex: i }))
        .filter(({ session: s }) => s.groupId === group.id),
    });
  });

  return clusters;
}

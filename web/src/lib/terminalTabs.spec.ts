import { describe, expect, it } from 'vitest';
import { groupTabClusters } from './terminalTabs';

const groups = [{ id: 'a' }, { id: 'b' }];

describe('groupTabClusters', () => {
  it('keeps ungrouped sessions in place', () => {
    const clusters = groupTabClusters([{ groupId: null }, {}], groups);
    expect(clusters.map((c) => c.type)).toEqual(['ungrouped', 'ungrouped']);
    expect(clusters.map((c) => (c.type === 'ungrouped' ? c.globalIndex : -1))).toEqual([0, 1]);
  });

  it('merges non adjacent sessions of one group at the first position', () => {
    const sessions = [{ groupId: 'a' }, { groupId: null }, { groupId: 'a' }];
    const clusters = groupTabClusters(sessions, groups);
    expect(clusters).toHaveLength(2);
    const [first, second] = clusters;
    expect(first.type).toBe('group');
    if (first.type === 'group') {
      expect(first.group.id).toBe('a');
      expect(first.sessions.map((m) => m.globalIndex)).toEqual([0, 2]);
    }
    expect(second.type).toBe('ungrouped');
  });

  it('treats a session whose group is gone as ungrouped', () => {
    const clusters = groupTabClusters([{ groupId: 'missing' }], groups);
    expect(clusters[0].type).toBe('ungrouped');
  });

  it('emits one cluster per group', () => {
    const clusters = groupTabClusters([{ groupId: 'a' }, { groupId: 'b' }, { groupId: 'a' }], groups);
    expect(clusters.map((c) => c.type)).toEqual(['group', 'group']);
  });
});

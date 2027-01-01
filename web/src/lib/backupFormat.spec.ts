import { describe, expect, it } from 'vitest';
import {
  buildExecutionLogText,
  formatDateTime,
  formatFileSize,
  formatJobDuration,
  getContainerDisplayName,
  getContainerRawName,
  getDockerConnectionLabel,
  getVisiblePages,
} from './backupFormat';

describe('formatFileSize', () => {
  it('reports zero and invalid sizes as empty', () => {
    expect(formatFileSize(0)).toBe('0 B');
    expect(formatFileSize(-5)).toBe('0 B');
    expect(formatFileSize(Number.NaN)).toBe('0 B');
  });

  it('scales by powers of 1024 with two decimals', () => {
    expect(formatFileSize(512)).toBe('512.00 B');
    expect(formatFileSize(1024)).toBe('1.00 KB');
    expect(formatFileSize(1024 * 1024 * 3.5)).toBe('3.50 MB');
    expect(formatFileSize(1024 ** 4)).toBe('1.00 TB');
  });
});

describe('formatDateTime', () => {
  it('keeps the empty placeholder', () => {
    expect(formatDateTime('')).toBe('-');
  });

  it('passes unparseable input straight through', () => {
    expect(formatDateTime('not-a-date')).toBe('not-a-date');
  });

  it('renders a real timestamp in the runtime locale', () => {
    const iso = '2026-01-02T03:04:05.000Z';
    expect(formatDateTime(iso)).toBe(new Date(iso).toLocaleString());
  });
});

describe('getVisiblePages', () => {
  it('lists every page when the total is small', () => {
    expect(getVisiblePages(1, 1)).toEqual([1]);
    expect(getVisiblePages(1, 3)).toEqual([1, 2, 3]);
  });

  it('marks both gaps when the current page sits in the middle', () => {
    expect(getVisiblePages(10, 20)).toEqual([1, -1, 8, 9, 10, 11, 12, -2, 20]);
  });

  it('drops the left gap near the start and the right gap near the end', () => {
    expect(getVisiblePages(2, 20)).toEqual([1, 2, 3, 4, -2, 20]);
    expect(getVisiblePages(20, 20)).toEqual([1, -1, 18, 19, 20]);
  });
});

describe('getContainerRawName', () => {
  it('returns empty for a missing container', () => {
    expect(getContainerRawName(null)).toBe('');
    expect(getContainerRawName(undefined)).toBe('');
  });

  it('prefers name, then names, then a short id', () => {
    expect(getContainerRawName({ name: 'api' })).toBe('api');
    expect(getContainerRawName({ names: ['/redis'] })).toBe('redis');
    expect(getContainerRawName({ id: 'abcdef1234567890' })).toBe('abcdef123456');
    expect(getContainerRawName({})).toBe('container');
  });

  it('strips a leading slash from the name', () => {
    expect(getContainerRawName({ name: '/postgres' })).toBe('postgres');
  });
});

describe('getContainerDisplayName', () => {
  it('combines name, image and state', () => {
    expect(getContainerDisplayName({ id: 'abcdef1234567890', name: 'api', image: 'nginx:1' })).toBe(
      'api (nginx:1) - [stopped]',
    );
  });

  it('derives running state from the status text', () => {
    expect(getContainerDisplayName({ id: 'x', name: 'api', image: 'nginx:1', status: 'Up 2 hours' })).toBe(
      'api (nginx:1) - [running]',
    );
  });

  it('falls back to the short id and unknown image', () => {
    expect(getContainerDisplayName({ id: 'abcdef1234567890' })).toBe('abcdef123456 (unknown) - [stopped]');
  });
});

describe('getDockerConnectionLabel', () => {
  it('names the local engine when there is no connection', () => {
    expect(getDockerConnectionLabel(null)).toBe('Local Docker Engine (Local Socket)');
  });

  it('describes ssh, tcp, socket and local targets', () => {
    expect(getDockerConnectionLabel({ name: 'host1', sshHost: '10.0.0.1' })).toBe('host1 — SSH: root@10.0.0.1:22');
    expect(getDockerConnectionLabel({ name: 'host2', tcpUrl: 'tcp://10.0.0.2:2375' })).toBe(
      'host2 — TCP: tcp://10.0.0.2:2375',
    );
    expect(getDockerConnectionLabel({ socketPath: '/var/run/docker.sock' })).toBe(
      'Docker Engine — Socket: /var/run/docker.sock',
    );
    expect(getDockerConnectionLabel({ hostType: 'local', isDefault: true })).toBe(
      'Docker Engine — Local Socket (Default)',
    );
  });

  it('falls back to driver or a generic remote label', () => {
    expect(getDockerConnectionLabel({ driver: 'podman' })).toBe('Docker Engine — podman');
    expect(getDockerConnectionLabel({ hostType: 'remote' })).toBe('Docker Engine — remote');
    expect(getDockerConnectionLabel({})).toBe('Docker Engine — Remote Host');
  });
});

describe('formatJobDuration', () => {
  it('needs both timestamps', () => {
    expect(formatJobDuration(null, '2026-01-02T03:04:05Z')).toBe('N/A');
    expect(formatJobDuration('2026-01-02T03:04:05Z', '')).toBe('N/A');
  });

  it('renders seconds with two decimals', () => {
    expect(formatJobDuration('2026-01-02T03:04:05Z', '2026-01-02T03:04:07.500Z')).toBe('2.50s');
  });
});

describe('buildExecutionLogText', () => {
  const job = {
    id: 'job-1',
    dbName: 'orders',
    dbType: 'postgresql',
    destType: 's3',
    filename: 'orders.sql.gz',
    status: 'success',
    startedAt: '2026-01-02T03:04:05Z',
    completedAt: '2026-01-02T03:04:07.500Z',
    fileSize: 1024 * 1024,
  };

  it('returns nothing without a job', () => {
    expect(buildExecutionLogText(null)).toBe('');
  });

  it('prefers live log lines when present', () => {
    const text = buildExecutionLogText(job, [
      { timestamp: '00:00:01', step: 'pull', message: 'started' },
      { timestamp: '00:00:02', message: 'no step' },
    ]);
    expect(text).toBe('[00:00:01] [PULL] started\n[00:00:02] [INFO] no step');
  });

  it('builds the report and marks a successful run', () => {
    const text = buildExecutionLogText(job);
    expect(text).toContain('Status       : SUCCESS');
    expect(text).toContain('Duration     : 2.50s');
    expect(text).toContain('Archive Size : 1.00 MB (1048576 bytes)');
    expect(text).toContain('Process completed successfully.');
  });

  it('prints the error and the running placeholder instead', () => {
    expect(buildExecutionLogText({ ...job, status: 'failed', errorMessage: 'disk full' })).toContain('disk full');
    expect(buildExecutionLogText({ ...job, status: 'running' })).toContain('currently in progress');
    expect(buildExecutionLogText({ ...job, startedAt: undefined, completedAt: undefined })).toContain(
      'Duration     : N/A',
    );
  });
});

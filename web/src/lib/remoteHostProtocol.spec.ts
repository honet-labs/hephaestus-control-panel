import { describe, expect, it } from 'vitest';
import { deviceTypeLabel, inferProtocol, protocolDefaults, protocolMeta } from './remoteHostProtocol';

describe('inferProtocol', () => {
  it('prefers the stored column', () => {
    expect(inferProtocol({ protocol: 'vnc', port: 3389 })).toBe('vnc');
  });

  it('falls back to the old port and tag encoding', () => {
    expect(inferProtocol({ port: 3389 })).toBe('rdp');
    expect(inferProtocol({ port: 2222, tags: ['rdp'] })).toBe('rdp');
    expect(inferProtocol({ port: 5900 })).toBe('vnc');
    expect(inferProtocol({ port: 23 })).toBe('telnet');
  });

  it('defaults to ssh', () => {
    expect(inferProtocol({ port: 22 })).toBe('ssh');
    expect(inferProtocol({})).toBe('ssh');
  });
});

describe('protocolDefaults', () => {
  it('rewrites another protocol default', () => {
    expect(protocolDefaults('rdp', { port: 22, username: 'root' })).toEqual({
      port: 3389,
      username: 'Administrator',
    });
  });

  it('keeps values the user typed', () => {
    expect(protocolDefaults('rdp', { port: 2222, username: 'deploy' })).toEqual({
      port: 2222,
      username: 'deploy',
    });
  });

  it('fills an empty form', () => {
    expect(protocolDefaults('telnet', { port: '', username: '' })).toEqual({ port: 23, username: '' });
  });
});

describe('labels', () => {
  it('falls back to the first entry for unknown values', () => {
    expect(protocolMeta('smtp').value).toBe('ssh');
    expect(deviceTypeLabel('printer')).toBe('VM Linux');
    expect(deviceTypeLabel('switch')).toBe('Switch');
  });
});

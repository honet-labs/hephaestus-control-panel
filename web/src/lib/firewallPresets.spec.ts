import { describe, expect, it } from 'vitest';
import { APPLICATION_TYPES, applyFirewallPreset, firewallPreset } from './firewallPresets';

describe('firewallPreset', () => {
  it('returns the named application', () => {
    expect(firewallPreset('HTTPS')).toEqual({ protocol: 'TCP', port: '443', desc: 'Allow HTTPS' });
  });

  it('falls back to Custom for an unknown name', () => {
    expect(firewallPreset('nope')).toBe(APPLICATION_TYPES.Custom);
  });
});

describe('applyFirewallPreset', () => {
  it('fills protocol, port and description', () => {
    const form = applyFirewallPreset('MySQL', { protocol: 'UDP', portRange: '', description: '' });
    expect(form).toEqual({ protocol: 'TCP', portRange: '3306', description: 'Allow MySQL' });
  });

  it('overwrites the description when the preset carries one', () => {
    const form = applyFirewallPreset('SSH', { protocol: 'TCP', portRange: '', description: 'bastion only' });
    expect(form.description).toBe('Allow SSH');
    expect(form.portRange).toBe('22');
  });

  it('clears the port for Custom but leaves the description alone', () => {
    const form = applyFirewallPreset('Custom', { protocol: 'UDP', portRange: '5000', description: 'voip' });
    expect(form).toEqual({ protocol: 'TCP', portRange: '', description: 'voip' });
  });
});

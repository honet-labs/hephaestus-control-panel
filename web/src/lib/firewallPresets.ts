// Firewall rule presets for the Remote Server firewall tab. Choosing an
// application fills the port and the description; a typed value is only
// overwritten by a preset that actually carries one.

export interface FirewallPreset {
  protocol: string;
  port: string;
  desc: string;
}

export const APPLICATION_TYPES: Record<string, FirewallPreset> = {
  Custom: { protocol: 'TCP', port: '', desc: '' },
  SSH: { protocol: 'TCP', port: '22', desc: 'Allow SSH' },
  TELNET: { protocol: 'TCP', port: '23', desc: 'Allow Telnet' },
  MySQL: { protocol: 'TCP', port: '3306', desc: 'Allow MySQL' },
  'SQL Server': { protocol: 'TCP', port: '1433', desc: 'Allow SQL Server' },
  HTTP: { protocol: 'TCP', port: '80', desc: 'Allow HTTP' },
  HTTPS: { protocol: 'TCP', port: '443', desc: 'Allow HTTPS' },
  'All TCP': { protocol: 'TCP', port: 'ALL', desc: 'Allow All TCP' },
  'All UDP': { protocol: 'UDP', port: 'ALL', desc: 'Allow All UDP' },
  ALL: { protocol: 'ALL', port: 'ALL', desc: 'Allow All Request' },
};

export const firewallPreset = (appType: string): FirewallPreset =>
  APPLICATION_TYPES[appType] ?? APPLICATION_TYPES.Custom;

export const applyFirewallPreset = (
  appType: string,
  form: { protocol: string; portRange: string; description: string },
) => {
  const preset = firewallPreset(appType);
  form.protocol = preset.protocol;
  form.portRange = preset.port;
  if (preset.desc) {
    form.description = preset.desc;
  }
  return form;
};

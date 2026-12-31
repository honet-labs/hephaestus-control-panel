// Protocol is how the panel reaches a host; device type is what the host is.
// They are independent fields and the API stores them separately.

export const PROTOCOLS = [
  {
    value: 'ssh',
    label: 'SSH',
    port: 22,
    username: 'root',
    hint: 'Secure Shell CLI for Linux hosts and network equipment (port 22).',
  },
  {
    value: 'rdp',
    label: 'RDP',
    port: 3389,
    username: 'Administrator',
    hint: 'Remote Desktop for Windows hosts (port 3389). A native .rdp file is offered when connecting.',
  },
  {
    value: 'vnc',
    label: 'VNC',
    port: 5900,
    username: '',
    hint: 'VNC is checked by opening the TCP port (default 5900). No embedded viewer yet.',
  },
  {
    value: 'telnet',
    label: 'Telnet',
    port: 23,
    username: '',
    hint: 'Telnet is checked by opening the TCP port (default 23). Plain text; prefer SSH when possible.',
  },
] as const;

export const DEVICE_TYPES = [
  { value: 'vm-linux', label: 'VM Linux' },
  { value: 'vm-windows', label: 'VM Windows' },
  { value: 'router', label: 'Router' },
  { value: 'switch', label: 'Switch' },
] as const;

export type RemoteProtocol = (typeof PROTOCOLS)[number]['value'];
export type RemoteDeviceType = (typeof DEVICE_TYPES)[number]['value'];

export const protocolMeta = (value?: string) => PROTOCOLS.find((p) => p.value === value) ?? PROTOCOLS[0];

export const deviceTypeLabel = (value?: string) =>
  DEVICE_TYPES.find((d) => d.value === value)?.label ?? DEVICE_TYPES[0].label;

// Port, username and tags carry the protocol of hosts saved before the column
// existed, so the list and the edit form read those as a fallback.
interface ProtocolCarrier {
  protocol?: string;
  port?: number;
  tags?: string[];
}

export const inferProtocol = (host: ProtocolCarrier): RemoteProtocol => {
  if (host.protocol) return host.protocol as RemoteProtocol;
  if (host.port === 3389 || host.tags?.includes('rdp')) return 'rdp';
  if (host.port === 5900 || host.tags?.includes('vnc')) return 'vnc';
  if (host.port === 23 || host.tags?.includes('telnet')) return 'telnet';
  return 'ssh';
};

// Changing protocol only replaces the port and username while they still hold
// another protocol's default, so a value typed by the user survives the change.
export const protocolDefaults = (protocol: RemoteProtocol, current: { port?: number | string; username?: string }) => {
  const next = protocolMeta(protocol);
  const defaultPorts: number[] = PROTOCOLS.map((p) => p.port);
  const port = !current.port || defaultPorts.includes(Number(current.port)) ? next.port : Number(current.port);
  const username =
    !current.username || PROTOCOLS.some((p) => p.username === current.username) ? next.username : current.username;
  return { port, username };
};

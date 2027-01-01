// Container restore modal seed data: the archived record can hold ports, env
// and the source connection in several shapes, so the normalising lives here
// instead of inside BackupView's openRestoreContainerModal.

export interface RestorePort {
  host: string;
  container: string;
}

export interface RestoreEnvVar {
  key: string;
  value: string;
}

export interface DockerConnectionIdLike {
  id?: string;
  isDefault?: boolean;
  hostType?: string;
}

export const parseRestorePorts = (ports: unknown, portBindings?: unknown): RestorePort[] => {
  const list: RestorePort[] = [];
  if (Array.isArray(ports)) {
    for (const p of ports) {
      if (typeof p === 'object' && p !== null) {
        const h = (p as any).hostPort || (p as any).host || '';
        const c = (p as any).containerPort || (p as any).container || '';
        if (h || c) {
          list.push({ host: String(h), container: String(c) });
        }
      } else if (typeof p === 'string') {
        const parts = p.split(':');
        if (parts.length === 2) {
          list.push({ host: parts[0], container: parts[1] });
        }
      }
    }
  } else if (portBindings && typeof portBindings === 'object') {
    for (const [containerPort, hostPort] of Object.entries(portBindings)) {
      list.push({ host: String(hostPort), container: String(containerPort) });
    }
  }
  return list;
};

export const parseRestoreEnv = (env: unknown): RestoreEnvVar[] => {
  const list: RestoreEnvVar[] = [];
  if (!Array.isArray(env)) return list;
  for (const item of env) {
    if (typeof item === 'object' && item !== null) {
      if ((item as any).key !== undefined) {
        list.push({ key: String((item as any).key), value: String((item as any).value || '') });
      }
    } else if (typeof item === 'string') {
      const idx = item.indexOf('=');
      if (idx !== -1) {
        list.push({ key: item.slice(0, idx), value: item.slice(idx + 1) });
      } else {
        list.push({ key: item, value: '' });
      }
    }
  }
  return list;
};

export const pickRestoreConnectionId = (backup: any, connections: DockerConnectionIdLike[] = []) => {
  const srcId = backup?.sourceConnectionId || backup?.sourceConnectionID;
  if (srcId && connections.some((c) => c.id === srcId)) return srcId;
  if (connections.length === 0) return '';
  const defConn = connections.find((c) => c.isDefault);
  return defConn?.id || connections[0]?.id || '';
};

// Backup Manager formatting rules: sizes, dates, pagination windows, Docker
// labels and the clipboard/plain-text execution report. Pure string and array
// work, so it lives outside the 5.4k-line BackupView where it can be tested.

export interface BackupLogLine {
  step?: string;
  message?: string;
  timestamp?: string;
}

export interface ContainerLike {
  id?: string;
  name?: string;
  names?: string[];
  image?: string;
  state?: string;
  status?: string;
}

export interface DockerConnectionLike {
  name?: string;
  sshHost?: string;
  sshUser?: string;
  sshPort?: number | string;
  tcpUrl?: string;
  socketPath?: string;
  hostType?: string;
  driver?: string;
  isDefault?: boolean;
}

export const formatFileSize = (bytes: number) => {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.floor(Math.log(bytes) / Math.log(1024));
  return `${(bytes / Math.pow(1024, i)).toFixed(2)} ${units[i]}`;
};

export const formatDateTime = (dateStr: string) => {
  if (!dateStr) return '-';
  try {
    const d = new Date(dateStr);
    return isNaN(d.getTime()) ? dateStr : d.toLocaleString();
  } catch {
    return dateStr;
  }
};

// Generic Pagination Helper. -1 and -2 mark the left and right ellipsis.
export const getVisiblePages = (current: number, total: number) => {
  const delta = 2;
  const range: number[] = [];
  for (let i = Math.max(2, current - delta); i <= Math.min(total - 1, current + delta); i++) {
    range.push(i);
  }
  if (current - delta > 2) {
    range.unshift(-1);
  }
  if (current + delta < total - 1) {
    range.push(-2);
  }
  range.unshift(1);
  if (total > 1 && !range.includes(total)) {
    range.push(total);
  }
  return range;
};

export const getContainerRawName = (c?: ContainerLike | null) => {
  if (!c) return '';
  let name = c.name;
  if (!name && Array.isArray(c.names) && c.names.length > 0) {
    name = c.names[0].replace(/^\//, '');
  }
  return (name || (c.id ? c.id.slice(0, 12) : 'container')).replace(/^\//, '');
};

export const getContainerDisplayName = (c: ContainerLike & { id: string }) => {
  let name = c.name;
  if (!name && Array.isArray(c.names) && c.names.length > 0) {
    name = c.names[0].replace(/^\//, '');
  }
  const image = c.image || 'unknown';
  const state = c.state || (c.status?.includes('Up') ? 'running' : 'stopped');
  return `${name || c.id.slice(0, 12)} (${image}) - [${state}]`;
};

export const getDockerConnectionLabel = (conn?: DockerConnectionLike | null) => {
  if (!conn) return 'Local Docker Engine (Local Socket)';
  const name = conn.name || 'Docker Engine';
  let details = '';
  if (conn.sshHost) {
    const user = conn.sshUser || 'root';
    const port = conn.sshPort || 22;
    details = `SSH: ${user}@${conn.sshHost}:${port}`;
  } else if (conn.tcpUrl) {
    details = `TCP: ${conn.tcpUrl}`;
  } else if (conn.socketPath) {
    details = `Socket: ${conn.socketPath}`;
  } else if (conn.hostType === 'local') {
    details = 'Local Socket';
  } else {
    details = conn.driver || conn.hostType || 'Remote Host';
  }
  const isDef = conn.isDefault ? ' (Default)' : '';
  return `${name} — ${details}${isDef}`;
};

export const formatJobDuration = (startedAt?: string | null, completedAt?: string | null) => {
  if (!startedAt || !completedAt) return 'N/A';
  return `${((new Date(completedAt).getTime() - new Date(startedAt).getTime()) / 1000).toFixed(2)}s`;
};

export const buildExecutionLogText = (h: any, logs: BackupLogLine[] = []) => {
  if (!h) return '';
  if (logs && logs.length > 0) {
    return logs.map((l) => `[${l.timestamp}] [${(l.step || 'INFO').toUpperCase()}] ${l.message}`).join('\n');
  }

  const started = h.startedAt ? new Date(h.startedAt).toLocaleString() : 'N/A';
  const completed = h.completedAt ? new Date(h.completedAt).toLocaleString() : 'N/A';
  const duration = formatJobDuration(h.startedAt, h.completedAt);

  let log = `=======================================================\n`;
  log += ` HEPHAESTUS BACKUP EXECUTION REPORT\n`;
  log += `=======================================================\n`;
  log += `Job ID       : ${h.id}\n`;
  log += `Target       : ${h.dbName} (${h.dbType})\n`;
  log += `Destination  : ${h.destType}\n`;
  log += `File Archive : ${h.filename}\n`;
  log += `Status       : ${h.status.toUpperCase()}\n`;
  log += `Started At   : ${started}\n`;
  log += `Completed At : ${completed}\n`;
  log += `Duration     : ${duration}\n`;
  log += `Archive Size : ${(h.fileSize / 1024 / 1024).toFixed(2)} MB (${h.fileSize} bytes)\n\n`;

  log += `----------------- EXECUTION LOGS ----------------------\n`;
  if (h.errorMessage) {
    log += `${h.errorMessage}\n`;
  } else if (h.status === 'running') {
    log += `[...] Process is currently in progress on background worker...\n`;
  } else {
    log += `[${completed}] Process completed successfully.\n`;
  }
  log += `=======================================================`;
  return log;
};

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch, nextTick } from 'vue';
import axios from '@/lib/api';
import { useAuthStore } from '../stores/auth';
import { useThemeStore } from '../stores/theme';
import InfoButton from '../components/InfoButton.vue';
import {
  Server,
  Cpu,
  Layers,
  HardDrive,
  Network,
  Monitor,
  Bell,
  BellOff,
  MoreHorizontal,
  RefreshCw,
  Plus,
  Search,
  LayoutGrid,
  List,
  Trash2,
  Edit2,
  Share2,
  History,
  ChevronRight,
  ChevronLeft,
  ArrowDown,
  ArrowUp,
  X,
  Check,
  AlertCircle,
  Box,
  Settings,
  Eye,
  EyeOff,
  Copy,
  ExternalLink,
} from 'lucide-vue-next';

interface DockerContainerMetric {
  id: string;
  containerId: string;
  containerName: string;
  containerHostname: string;
  imageName: string;
  runtime: string;
  hostname: string;
  ipAddress: string;
  environment: string;
  isOnline: boolean;
  cpuPct: number | null;
  cpuTotalNs: number;
  cpuKernelNs: number;
  cpuUserNs: number;
  memPct: number | null;
  memUsageBytes: number;
  memLimitBytes: number;
  memCacheBytes: number;
  netRxBytes: number;
  netTxBytes: number;
  netRxRateMb: number;
  netTxRateMb: number;
  netRxDropped: number;
  netTxDropped: number;
  blockReadBytes: number;
  blockWriteBytes: number;
  blockReadRateMb: number;
  blockWriteRateMb: number;
  lastUpdated: string;
}

interface DiskMetric {
  mountpoint: string;
  device?: string;
  fsType?: string;
  usagePct: number;
  usedBytes: number;
  totalBytes: number;
  freeBytes: number;
  usageHuman: string;
}

interface LiveMetrics {
  isOnline: boolean;
  detectedHostname?: string;
  agentVersion: string;
  hasOtel: boolean;
  cpuPct: number | null;
  cpuCount: number;
  cpuPhysicalCount?: number;
  cpuLoad1m?: number | null;
  cpuLoad5m?: number | null;
  cpuLoad15m?: number | null;
  memPct: number | null;
  memUsedBytes: number;
  memFreeBytes: number;
  memTotalBytes: number;
  diskPct: number | null;
  diskUsedBytes?: number;
  diskFreeBytes?: number;
  diskTotalBytes?: number;
  disks: DiskMetric[];
  netDownloadMb: number;
  netUploadMb: number;
  netTotalMb: number;
  uptimeSeconds?: number | null;
  uptimeHuman?: string;
  osVersion?: string;
  temperature?: number | null;
  gpuUsagePct?: number | null;
  lastUpdated: string;
}

interface MonitoringInstance {
  id: string;
  name: string;
  host: string;
  ipAddress: string;
  hostname?: string;
  port: number;
  instanceType: string;
  groupName: string;
  tags: string[];
  prometheusTarget: string;
  remoteHostId?: string;
  metricSource?: 'ssh' | 'prometheus' | 'zabbix';
  lastMetricsAt?: string;
  userId?: number;
  ownerUsername?: string;
  visibility: string;
  alertEnabled: boolean;
  notes?: string;
  isOwner: boolean;
  userPermission?: string;
  sharesCount: number;
  createdAt: string;
  updatedAt: string;
  liveMetrics?: LiveMetrics;
}

interface MetricPoint {
  timestamp: number;
  value: number;
}

interface InstanceHistory {
  instanceId: string;
  timeRange: string;
  cpu: MetricPoint[];
  memory: MetricPoint[];
  disk: MetricPoint[];
  netIn: MetricPoint[];
  netOut: MetricPoint[];
}

interface RemoteHostItem {
  id: string;
  name: string;
  host: string;
  port: number;
  groupName?: string;
  username?: string;
  authType?: string;
}

interface UserOption {
  id: number;
  username: string;
  role: string;
}

interface ShareItem {
  id: string;
  instanceId: string;
  userId: number;
  username: string;
  permission: string;
  sharedByUsername?: string;
  createdAt: string;
}

const authStore = useAuthStore();
const themeStore = useThemeStore();

// Top Navigation Tabs ('servers' | 'containers')
const activeTab = ref<'servers' | 'containers'>('servers');

// State
const instances = ref<MonitoringInstance[]>([]);
const groups = ref<string[]>([]);
const loading = ref(false);
const refreshing = ref(false);
const searchQuery = ref('');
const selectedGroup = ref('all');
const selectedTag = ref('all');
const loadSavedAutoRefresh = (): number => {
  try {
    const raw = localStorage.getItem('hcp_monitoring_auto_refresh');
    if (raw !== null) {
      const parsed = Number(raw);
      if (!isNaN(parsed) && [0, 15, 30, 60, 300].includes(parsed)) {
        return parsed;
      }
    }
  } catch {
    // ignore
  }
  return 30; // 30s default
};

const viewMode = ref<'grid' | 'list'>('grid');
const autoRefreshInterval = ref<number>(loadSavedAutoRefresh());
const activeDropdownId = ref<string | null>(null);
const engineStatus = ref<{
  lastPolledAt: string;
  pollIntervalSeconds: number;
  isPolling: boolean;
  cachedInstances: number;
  cachedContainers?: number;
} | null>(null);

// Docker Containers State
const dockerContainers = ref<DockerContainerMetric[]>([]);
const loadingContainers = ref(false);
const containerSearch = ref('');
const containerHostFilter = ref('ALL');
const containerSortBy = ref<'usage' | 'name' | 'cpu' | 'mem' | 'host'>('usage');
const containerSortDir = ref<'asc' | 'desc'>('desc');
const containerViewMode = ref<'grid' | 'table'>('grid');

// Notification
const notification = ref<{ text: string; type: 'success' | 'error' } | null>(null);
const showNotice = (text: string, type: 'success' | 'error' = 'success') => {
  notification.value = { text, type };
  setTimeout(() => {
    notification.value = null;
  }, 3000);
};

// Auto refresh timer
let refreshTimer: any = null;

const lastPolledHuman = computed(() => {
  if (engineStatus.value?.lastPolledAt) {
    const d = new Date(engineStatus.value.lastPolledAt);
    if (!isNaN(d.getTime()) && d.getFullYear() > 2000) {
      return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
    }
  }
  return '';
});

const fetchEngineStatus = async () => {
  try {
    const res = await axios.get('/api/v1/monitoring/instances/engine/status');
    if (res.data?.success) {
      engineStatus.value = res.data.data;
    }
  } catch {
    // ignore
  }
};

const triggerPollNow = async () => {
  refreshing.value = true;
  try {
    const res = await axios.post('/api/v1/monitoring/instances/poll-now', null, {
      params: {
        group: selectedGroup.value !== 'all' ? selectedGroup.value : undefined,
        tag: selectedTag.value !== 'all' ? selectedTag.value : undefined,
      },
    });
    if (res.data?.instances && Array.isArray(res.data.instances)) {
      instances.value = res.data.instances;
    } else {
      await fetchInstances(true);
    }
    if (res.data?.data) {
      engineStatus.value = res.data.data;
    } else {
      await fetchEngineStatus();
    }
    await fetchDockerContainers(false);
    showNotice('Metrics successfully refreshed from Prometheus, SSH and Zabbix');
  } catch (err: any) {
    showNotice(err.response?.data?.error || 'Failed to poll metrics', 'error');
  } finally {
    refreshing.value = false;
  }
};

// ECharts Dynamic Loader
const getECharts = async () => {
  try {
    const mod = await import('echarts');
    return mod;
  } catch (e) {
    if ((window as any).echarts) return (window as any).echarts;
    return null;
  }
};

// Tooltip for a usable-vs-nominal size cell. Kept in the script because nested
// template literals inside an attribute break the template parser.
const usableSizeTitle = (bytes: number, spec: string): string =>
  `Usable: ${(bytes / 1073741824).toFixed(1)} GB${spec ? ` | Spec: ${spec}` : ''}`;

// -----------------------------------------------------------------------------
// Fetch Data
// -----------------------------------------------------------------------------
const fetchInstances = async (silent = false) => {
  if (!silent) loading.value = true;
  else refreshing.value = true;
  try {
    const res = await axios.get('/api/v1/monitoring/instances', {
      params: {
        group: selectedGroup.value !== 'all' ? selectedGroup.value : undefined,
        tag: selectedTag.value !== 'all' ? selectedTag.value : undefined,
        metrics: 'true',
      },
    });
    if (res.data?.success) {
      instances.value = res.data.data || [];
    }
  } catch (err: any) {
    if (!silent) {
      showNotice(err.response?.data?.error || 'Failed to load instances', 'error');
    }
  } finally {
    loading.value = false;
    refreshing.value = false;
  }
};

const fetchGroups = async () => {
  try {
    const res = await axios.get('/api/v1/monitoring/instances/groups');
    if (res.data?.success) {
      groups.value = res.data.data || [];
    }
  } catch {
    // ignore
  }
};

// Distinct Tags from loaded instances
const availableTags = computed(() => {
  const set = new Set<string>();
  instances.value.forEach((inst) => {
    if (inst.tags) {
      inst.tags.forEach((t) => set.add(t));
    }
  });
  return Array.from(set).sort();
});

// Filtered instances
const filteredInstances = computed(() => {
  return instances.value.filter((inst) => {
    // Search
    if (searchQuery.value) {
      const q = searchQuery.value.toLowerCase();
      const matchName = inst.name.toLowerCase().includes(q);
      const matchHost = inst.host.toLowerCase().includes(q);
      const matchIP = inst.ipAddress?.toLowerCase().includes(q);
      const matchGroup = inst.groupName?.toLowerCase().includes(q);
      const matchTag = inst.tags?.some((t) => t.toLowerCase().includes(q));
      if (!matchName && !matchHost && !matchIP && !matchGroup && !matchTag) {
        return false;
      }
    }
    // Group filter
    if (selectedGroup.value !== 'all' && inst.groupName !== selectedGroup.value) {
      return false;
    }
    // Tag filter
    if (selectedTag.value !== 'all' && (!inst.tags || !inst.tags.includes(selectedTag.value))) {
      return false;
    }
    return true;
  });
});

// -----------------------------------------------------------------------------
// Alert & Priority Thresholds Configuration (Warning default 80%, Critical default 90%)
// -----------------------------------------------------------------------------
const DEFAULT_WARNING_THRESHOLD = 80;
const DEFAULT_CRITICAL_THRESHOLD = 90;

const loadSavedThresholds = () => {
  try {
    const raw = localStorage.getItem('hcp_monitoring_thresholds');
    if (raw) {
      const parsed = JSON.parse(raw);
      const w = Number(parsed.warning);
      const c = Number(parsed.critical);
      if (!isNaN(w) && !isNaN(c) && w > 0 && c > w) {
        return { warning: w, critical: c };
      }
    }
  } catch {
    // ignore
  }
  return { warning: DEFAULT_WARNING_THRESHOLD, critical: DEFAULT_CRITICAL_THRESHOLD };
};

const savedThresholds = loadSavedThresholds();
const warningThreshold = ref<number>(savedThresholds.warning);
const criticalThreshold = ref<number>(savedThresholds.critical);
const showSettingsModal = ref(false);

const editWarningThreshold = ref<number>(warningThreshold.value);
const editCriticalThreshold = ref<number>(criticalThreshold.value);
const pendingAutoRefresh = ref<number>(autoRefreshInterval.value);

const openSettingsModal = () => {
  editWarningThreshold.value = warningThreshold.value;
  editCriticalThreshold.value = criticalThreshold.value;
  pendingAutoRefresh.value = autoRefreshInterval.value;
  showSettingsModal.value = true;
};

const saveSettings = async () => {
  const w = Number(editWarningThreshold.value);
  const c = Number(editCriticalThreshold.value);
  if (isNaN(w) || isNaN(c) || w <= 0 || c <= 0) {
    showNotice('Thresholds must be positive numbers', 'error');
    return;
  }
  if (w >= c) {
    showNotice('Warning threshold must be lower than critical threshold', 'error');
    return;
  }

  // 1. Save & Apply Thresholds
  warningThreshold.value = w;
  criticalThreshold.value = c;
  try {
    localStorage.setItem('hcp_monitoring_thresholds', JSON.stringify({ warning: w, critical: c }));
  } catch {
    // ignore
  }

  // 2. Save & Apply Auto-Refresh Interval
  const sec = Number(pendingAutoRefresh.value);
  await setAutoRefresh(sec);
  try {
    localStorage.setItem('hcp_monitoring_auto_refresh', String(sec));
  } catch {
    // ignore
  }

  showNotice(
    `Settings saved: Auto Refresh ${sec === 0 ? 'Paused' : sec < 60 ? `${sec}s` : `${sec / 60}m`}, Thresholds ${w}% / ${c}%`,
  );
  showSettingsModal.value = false;
};

const resetSettingsToDefault = () => {
  editWarningThreshold.value = DEFAULT_WARNING_THRESHOLD;
  editCriticalThreshold.value = DEFAULT_CRITICAL_THRESHOLD;
  pendingAutoRefresh.value = 30;
};

const applyPreset = (w: number, c: number) => {
  editWarningThreshold.value = w;
  editCriticalThreshold.value = c;
};

// -----------------------------------------------------------------------------
// Overall Host Storage Calculation & Mount Filtering
// -----------------------------------------------------------------------------
interface OverallDiskInfo {
  pct: number | null;
  usedBytes: number;
  totalBytes: number;
  freeBytes: number;
}

// Helper to identify virtual, loop, snap, boot, and non-storage mounts
const isIgnoredMount = (mount?: string, device?: string, fsType?: string): boolean => {
  if (!mount) return true;
  const m = mount.toLowerCase().trim();
  const d = (device || '').toLowerCase().trim();
  const t = (fsType || '').toLowerCase().trim();

  // 1. Snaps & Loop Devices
  if (m.startsWith('/snap') || m.startsWith('/var/lib/snapd') || m.includes('/snap/')) return true;
  if (d.startsWith('/dev/loop') || d.startsWith('loop')) return true;

  // 2. Read-only / Virtual / Ephemeral Filesystems
  if (
    t === 'squashfs' ||
    t === 'tmpfs' ||
    t === 'devtmpfs' ||
    t === 'overlay' ||
    t === 'iso9660' ||
    t === 'udf' ||
    t === 'autofs' ||
    t === 'fuse.lxcfs'
  )
    return true;
  if (d === 'tmpfs' || d === 'devtmpfs' || d === 'udev' || d === 'none' || d === 'shm' || d === 'overlay') return true;

  // 3. Boot & EFI partitions (standard Linux kernel rotation leaves /boot at 80-90% without risking system capacity)
  if (m === '/boot' || m.startsWith('/boot/') || m === '/efi' || m.startsWith('/efi/')) return true;

  // 4. System / Virtual tree mounts & Config/Secret file binds (Docker / LXC / Kubelet)
  if (
    m === '/dev' ||
    m.startsWith('/dev/') ||
    m === '/run' ||
    m.startsWith('/run/') ||
    m === '/sys' ||
    m.startsWith('/sys/') ||
    m === '/proc' ||
    m.startsWith('/proc/')
  )
    return true;
  if (m === '/etc' || m.startsWith('/etc/')) return true;

  // 5. Optical drives / CD-ROM / Media mounts
  if (d.startsWith('/dev/sr') || d.startsWith('/dev/cdrom') || m.startsWith('/media') || m.startsWith('/mnt/cdrom'))
    return true;

  // 6. Docker / Container internal storage layers and container volumes
  if (
    m.includes('/docker/overlay2') ||
    m.includes('/docker/containers') ||
    m.includes('/var/lib/docker') ||
    m.includes('/containerd/') ||
    m.includes('/kubelet/')
  )
    return true;

  return false;
};

const getOverallDisk = (inst: MonitoringInstance): OverallDiskInfo => {
  if (inst.liveMetrics?.disks && inst.liveMetrics.disks.length > 0) {
    let sumUsed = 0;
    let sumTotal = 0;
    let hasValidDisk = false;
    for (const d of inst.liveMetrics.disks) {
      if (isIgnoredMount(d.mountpoint, d.device, d.fsType)) continue;
      // Skip empty or invalid partitions
      if (!d.totalBytes || d.totalBytes <= 0) continue;
      sumUsed += d.usedBytes || 0;
      sumTotal += d.totalBytes;
      hasValidDisk = true;
    }
    if (hasValidDisk && sumTotal > 0) {
      const pct = Math.round((sumUsed / sumTotal) * 1000) / 10;
      return {
        pct,
        usedBytes: sumUsed,
        totalBytes: sumTotal,
        freeBytes: Math.max(0, sumTotal - sumUsed),
      };
    }
    // Fallback: if all disks were ignored, use root "/" or first available disk with positive capacity
    const rootDisk =
      inst.liveMetrics.disks.find((d) => d.mountpoint === '/' && (d.totalBytes || 0) > 0) ||
      inst.liveMetrics.disks.find((d) => (d.totalBytes || 0) > 0);
    if (rootDisk && (rootDisk.totalBytes || 0) > 0) {
      const pct = Math.round(((rootDisk.usedBytes || 0) / rootDisk.totalBytes) * 1000) / 10;
      return {
        pct,
        usedBytes: rootDisk.usedBytes || 0,
        totalBytes: rootDisk.totalBytes,
        freeBytes: Math.max(0, rootDisk.totalBytes - (rootDisk.usedBytes || 0)),
      };
    }
  }

  const used = inst.liveMetrics?.diskUsedBytes || 0;
  const total = inst.liveMetrics?.diskTotalBytes || 0;
  const pct =
    inst.liveMetrics?.diskPct !== null && inst.liveMetrics?.diskPct !== undefined ? inst.liveMetrics.diskPct : null;

  return {
    pct,
    usedBytes: used,
    totalBytes: total,
    freeBytes: Math.max(0, total - used),
  };
};

// -----------------------------------------------------------------------------
// Resource Status & Smart Priority Sorting
// -----------------------------------------------------------------------------
interface InstanceStatus {
  maxUsage: number;
  criticalResource: 'cpu' | 'memory' | 'disk' | null;
  criticalMount?: string | null;
  severity: 'critical' | 'warning' | 'normal' | 'offline';
  cpu: number;
  memory: number;
  disk: number;
}

const getInstanceStatus = (inst: MonitoringInstance): InstanceStatus => {
  if (!inst.liveMetrics || !inst.liveMetrics.isOnline) {
    return {
      maxUsage: -1,
      criticalResource: null,
      criticalMount: null,
      severity: 'offline',
      cpu: 0,
      memory: 0,
      disk: 0,
    };
  }

  const cpu = typeof inst.liveMetrics.cpuPct === 'number' ? inst.liveMetrics.cpuPct : 0;
  const memory = typeof inst.liveMetrics.memPct === 'number' ? inst.liveMetrics.memPct : 0;
  const overallDisk = getOverallDisk(inst);
  const disk =
    typeof overallDisk.pct === 'number'
      ? overallDisk.pct
      : typeof inst.liveMetrics.diskPct === 'number'
        ? inst.liveMetrics.diskPct
        : 0;

  let maxUsage = cpu;
  let criticalResource: 'cpu' | 'memory' | 'disk' = 'cpu';

  if (memory > maxUsage) {
    maxUsage = memory;
    criticalResource = 'memory';
  }
  if (disk > maxUsage) {
    maxUsage = disk;
    criticalResource = 'disk';
  }

  const wThreshold = Number(warningThreshold.value) || DEFAULT_WARNING_THRESHOLD;
  const cThreshold = Number(criticalThreshold.value) || DEFAULT_CRITICAL_THRESHOLD;

  let severity: 'critical' | 'warning' | 'normal' = 'normal';
  if (maxUsage >= cThreshold) {
    severity = 'critical';
  } else if (maxUsage >= wThreshold) {
    severity = 'warning';
  }

  return {
    maxUsage,
    criticalResource: severity === 'normal' ? null : criticalResource,
    criticalMount: null,
    severity,
    cpu,
    memory,
    disk,
  };
};

// Sorted Instances: Critical first, then Warning, then Normal, then Offline
const sortedInstances = computed(() => {
  const list = [...filteredInstances.value];
  return list.sort((a, b) => {
    const statusA = getInstanceStatus(a);
    const statusB = getInstanceStatus(b);

    const tierMap = { critical: 0, warning: 1, normal: 2, offline: 3 };
    const tierA = tierMap[statusA.severity];
    const tierB = tierMap[statusB.severity];

    if (tierA !== tierB) {
      return tierA - tierB;
    }

    if (statusA.severity === 'critical' || statusA.severity === 'warning') {
      if (Math.abs(statusB.maxUsage - statusA.maxUsage) > 0.05) {
        return statusB.maxUsage - statusA.maxUsage;
      }
    }

    if (statusA.severity === 'normal') {
      if (Math.abs(statusB.maxUsage - statusA.maxUsage) > 0.05) {
        return statusB.maxUsage - statusA.maxUsage;
      }
    }

    return a.name.localeCompare(b.name);
  });
});

// Summary stats across filtered inventory
const inventoryStatusSummary = computed(() => {
  let criticalCount = 0;
  let warningCount = 0;
  let normalCount = 0;
  let offlineCount = 0;

  for (const inst of filteredInstances.value) {
    const s = getInstanceStatus(inst);
    if (s.severity === 'critical') criticalCount++;
    else if (s.severity === 'warning') warningCount++;
    else if (s.severity === 'normal') normalCount++;
    else offlineCount++;
  }

  return { criticalCount, warningCount, normalCount, offlineCount };
});

// Modal live preview counts based on pending slider values
const previewModalCounts = computed(() => {
  let serverCritical = 0;
  let serverWarning = 0;
  let serverNormal = 0;
  const w = Number(editWarningThreshold.value) || 80;
  const c = Number(editCriticalThreshold.value) || 90;

  for (const inst of instances.value) {
    if (!inst.liveMetrics?.isOnline) continue;
    const cpu = typeof inst.liveMetrics.cpuPct === 'number' ? inst.liveMetrics.cpuPct : 0;
    const mem = typeof inst.liveMetrics.memPct === 'number' ? inst.liveMetrics.memPct : 0;
    const overallDisk = getOverallDisk(inst);
    const disk =
      typeof overallDisk.pct === 'number'
        ? overallDisk.pct
        : typeof inst.liveMetrics.diskPct === 'number'
          ? inst.liveMetrics.diskPct
          : 0;
    const maxVal = Math.max(cpu, mem, disk);
    if (maxVal >= c) serverCritical++;
    else if (maxVal >= w) serverWarning++;
    else serverNormal++;
  }

  let containerCritical = 0;
  let containerWarning = 0;
  let containerNormal = 0;
  for (const ctr of dockerContainers.value) {
    const cpu = ctr.cpuPct ?? 0;
    const mem = ctr.memPct ?? 0;
    const maxVal = Math.max(cpu, mem);
    if (maxVal >= c) containerCritical++;
    else if (maxVal >= w) containerWarning++;
    else containerNormal++;
  }

  return {
    server: { critical: serverCritical, warning: serverWarning, normal: serverNormal },
    container: { critical: containerCritical, warning: containerWarning, normal: containerNormal },
    critical: serverCritical + containerCritical,
    warning: serverWarning + containerWarning,
    normal: serverNormal + containerNormal,
  };
});

// -----------------------------------------------------------------------------
// Pagination Logic (Grid: max 9 items, Table: max 12 items)
// -----------------------------------------------------------------------------
const GRID_PAGE_SIZE = 9;
const gridPage = ref(1);
const gridTotalPages = computed(() => Math.max(1, Math.ceil(sortedInstances.value.length / GRID_PAGE_SIZE)));
const paginatedGridInstances = computed(() => {
  const start = (gridPage.value - 1) * GRID_PAGE_SIZE;
  return sortedInstances.value.slice(start, start + GRID_PAGE_SIZE);
});

const TABLE_PAGE_SIZE = 12;
const tablePage = ref(1);
const tableTotalPages = computed(() => Math.max(1, Math.ceil(sortedInstances.value.length / TABLE_PAGE_SIZE)));
const paginatedTableInstances = computed(() => {
  const start = (tablePage.value - 1) * TABLE_PAGE_SIZE;
  return sortedInstances.value.slice(start, start + TABLE_PAGE_SIZE);
});

const getVisiblePages = (current: number, total: number): number[] => {
  if (total <= 7) {
    return Array.from({ length: total }, (_, i) => i + 1);
  }
  if (current <= 4) {
    return [1, 2, 3, 4, 5, -1, total];
  }
  if (current >= total - 3) {
    return [1, -1, total - 4, total - 3, total - 2, total - 1, total];
  }
  return [1, -1, current - 1, current, current + 1, -1, total];
};

// Reset page to 1 on filter or threshold changes
watch([searchQuery, selectedGroup, selectedTag, warningThreshold, criticalThreshold], () => {
  gridPage.value = 1;
  tablePage.value = 1;
});

// Clamp pages within valid bounds
watch(gridTotalPages, (newTotal) => {
  if (gridPage.value > newTotal) {
    gridPage.value = newTotal;
  }
});

watch(tableTotalPages, (newTotal) => {
  if (tablePage.value > newTotal) {
    tablePage.value = newTotal;
  }
});

// Toggle alert notification
const toggleAlert = async (inst: MonitoringInstance) => {
  try {
    const nextState = !inst.alertEnabled;
    inst.alertEnabled = nextState;
    await axios.put(`/api/v1/monitoring/instances/${inst.id}/alert`, {
      alertEnabled: nextState,
    });
    showNotice(`Alerts ${nextState ? 'enabled' : 'muted'} for ${inst.name}`);
  } catch (err: any) {
    inst.alertEnabled = !inst.alertEnabled;
    showNotice(err.response?.data?.error || 'Failed to update alert setting', 'error');
  }
};

// -----------------------------------------------------------------------------
// History Modal & ECharts Visualizer
// -----------------------------------------------------------------------------
interface HistoryTarget {
  type: 'server' | 'container';
  id: string;
  name: string;
  subtext: string;
  targetInfo: string;
  rawServer?: MonitoringInstance;
  rawContainer?: DockerContainerMetric;
}

const showHistoryModal = ref(false);
const historyTarget = ref<HistoryTarget | null>(null);
const historyTimeRange = ref<'1h' | '6h' | '24h' | '7d'>('24h');
const historyActiveMetric = ref<'cpu' | 'memory' | 'disk' | 'network'>('cpu');
const historyData = ref<InstanceHistory | null>(null);
const loadingHistory = ref(false);
const chartDomRef = ref<HTMLDivElement | null>(null);
let historyChartInstance: any = null;

const openHistoryModal = async (inst: MonitoringInstance) => {
  activeDropdownId.value = null;
  const isSsh = isSshInstance(inst);
  const targetInfo = isSsh
    ? `ssh://${inst.ipAddress || inst.host}:${inst.port || 22}`
    : inst.metricSource === 'zabbix'
      ? `Zabbix API: ${inst.ipAddress || inst.host}`
      : inst.prometheusTarget || `${inst.ipAddress || inst.host}:${inst.port || 8889}`;

  historyTarget.value = {
    type: 'server',
    id: inst.id,
    name: inst.name,
    subtext: `Host: ${inst.host} | Group: ${inst.groupName || 'Default'}`,
    targetInfo: targetInfo,
    rawServer: inst,
  };
  showHistoryModal.value = true;
  await fetchHistoryData();
};

const openContainerHistoryModal = async (c: DockerContainerMetric) => {
  activeDropdownId.value = null;
  historyTarget.value = {
    type: 'container',
    id: c.containerId || c.containerName,
    name: c.containerName,
    subtext: `Host Node: ${c.hostname} (${c.ipAddress}) | Image: ${c.imageName}`,
    targetInfo: `${c.hostname} (${c.ipAddress}) : ${c.containerName}`,
    rawContainer: c,
  };
  showHistoryModal.value = true;
  await fetchHistoryData();
};

const closeHistoryModal = () => {
  showHistoryModal.value = false;
  historyTarget.value = null;
  historyData.value = null;
  if (historyChartInstance) {
    historyChartInstance.dispose();
    historyChartInstance = null;
  }
};

const fetchingSshId = ref<string | null>(null);

const fetchSSHMetrics = async (inst: MonitoringInstance) => {
  activeDropdownId.value = null;
  fetchingSshId.value = inst.id;
  try {
    const res = await axios.post(`/api/v1/monitoring/instances/${inst.id}/fetch-ssh`);
    if (res.data?.success && res.data.data) {
      inst.liveMetrics = res.data.data;
      showNotice(`SSH telemetry updated for ${inst.name}`);
    } else {
      showNotice(res.data?.message || 'Failed to fetch metrics via SSH', 'error');
    }
  } catch (err: any) {
    showNotice(err.response?.data?.details || err.response?.data?.error || 'Failed to fetch metrics via SSH', 'error');
  } finally {
    fetchingSshId.value = null;
  }
};

const fetchHistoryData = async () => {
  if (!historyTarget.value) return;
  loadingHistory.value = true;
  try {
    let res;
    if (historyTarget.value.type === 'server') {
      res = await axios.get(`/api/v1/monitoring/instances/${historyTarget.value.id}/history`, {
        params: { range: historyTimeRange.value },
      });
    } else {
      const c = historyTarget.value.rawContainer;
      res = await axios.get('/api/v1/monitoring/containers/history', {
        params: {
          containerId: c?.containerId || '',
          containerName: c?.containerName || historyTarget.value.name,
          hostname: c?.hostname || '',
          ipAddress: c?.ipAddress || '',
          range: historyTimeRange.value,
        },
      });
    }
    if (res.data?.success) {
      historyData.value = res.data.data;
      nextTick(() => {
        renderHistoryChart();
      });
    }
  } catch (err: any) {
    showNotice(err.response?.data?.error || 'Failed to load telemetry history', 'error');
  } finally {
    loadingHistory.value = false;
  }
};

const renderHistoryChart = async () => {
  if (!chartDomRef.value || !historyData.value) return;
  const echarts = await getECharts();
  if (!echarts) return;

  if (historyChartInstance) {
    historyChartInstance.dispose();
  }

  const isDark = themeStore.isDark;
  historyChartInstance = echarts.init(chartDomRef.value, isDark ? 'dark' : undefined);

  let seriesConfig: any[] = [];
  let yAxisName = '%';
  let yMax: number | undefined = 100;

  if (historyActiveMetric.value === 'cpu') {
    yAxisName = 'CPU (%)';
    const cpuPoints = historyData.value.cpu.map((p) => [p.timestamp * 1000, p.value]);
    seriesConfig = [
      {
        name: 'CPU Usage',
        type: 'line',
        smooth: true,
        showSymbol: false,
        data: cpuPoints,
        lineStyle: { width: 2, color: '#10b981' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(16, 185, 129, 0.35)' },
            { offset: 1, color: 'rgba(16, 185, 129, 0.02)' },
          ]),
        },
      },
    ];
  } else if (historyActiveMetric.value === 'memory') {
    yAxisName = 'Memory (%)';
    const memPoints = historyData.value.memory.map((p) => [p.timestamp * 1000, p.value]);
    seriesConfig = [
      {
        name: 'Memory Usage',
        type: 'line',
        smooth: true,
        showSymbol: false,
        data: memPoints,
        lineStyle: { width: 2, color: '#3b82f6' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(59, 130, 246, 0.35)' },
            { offset: 1, color: 'rgba(59, 130, 246, 0.02)' },
          ]),
        },
      },
    ];
  } else if (historyActiveMetric.value === 'disk') {
    const isContainer = historyTarget.value?.type === 'container';
    yAxisName = isContainer ? 'MB/s' : 'Disk (%)';
    yMax = isContainer ? undefined : 100;
    const diskPoints = historyData.value.disk.map((p) => [p.timestamp * 1000, p.value]);
    seriesConfig = [
      {
        name: isContainer ? 'Block I/O' : 'Disk Usage',
        type: 'line',
        smooth: true,
        showSymbol: false,
        data: diskPoints,
        lineStyle: { width: 2, color: '#f59e0b' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(245, 158, 11, 0.35)' },
            { offset: 1, color: 'rgba(245, 158, 11, 0.02)' },
          ]),
        },
      },
    ];
  } else if (historyActiveMetric.value === 'network') {
    yAxisName = 'MB/s';
    yMax = undefined;
    const inPoints = historyData.value.netIn.map((p) => [p.timestamp * 1000, p.value]);
    const outPoints = historyData.value.netOut.map((p) => [p.timestamp * 1000, p.value]);
    seriesConfig = [
      {
        name: 'Download (In)',
        type: 'line',
        smooth: true,
        showSymbol: false,
        data: inPoints,
        lineStyle: { width: 2, color: '#06b6d4' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(6, 182, 212, 0.3)' },
            { offset: 1, color: 'rgba(6, 182, 212, 0.02)' },
          ]),
        },
      },
      {
        name: 'Upload (Out)',
        type: 'line',
        smooth: true,
        showSymbol: false,
        data: outPoints,
        lineStyle: { width: 2, color: '#8b5cf6' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(139, 92, 246, 0.3)' },
            { offset: 1, color: 'rgba(139, 92, 246, 0.02)' },
          ]),
        },
      },
    ];
  }

  const option = {
    backgroundColor: 'transparent',
    tooltip: {
      trigger: 'axis',
      backgroundColor: isDark ? '#111624' : '#ffffff',
      borderColor: isDark ? '#1f283d' : '#e2e8f0',
      textStyle: { color: isDark ? '#f1f5f9' : '#0f172a', fontSize: 12 },
      formatter: (params: any) => {
        if (!params || !params.length) return '';
        const d = new Date(params[0].value[0]);
        const timeStr = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
        let html = `<div class="font-bold mb-1">${timeStr}</div>`;
        const isContainer = historyTarget.value?.type === 'container';
        params.forEach((item: any) => {
          const val = item.value[1];
          const unit =
            historyActiveMetric.value === 'network' || (historyActiveMetric.value === 'disk' && isContainer)
              ? ' MB/s'
              : '%';
          html += `<div class="flex items-center gap-2 text-xs">
            <span style="display:inline-block;width:8px;height:8px;border-radius:50%;background:${item.color};"></span>
            <span>${item.seriesName}: <strong>${val !== undefined ? val + unit : 'N/A'}</strong></span>
          </div>`;
        });
        return html;
      },
    },
    grid: {
      top: 30,
      left: 50,
      right: 20,
      bottom: 30,
    },
    xAxis: {
      type: 'time',
      axisLine: { lineStyle: { color: isDark ? '#334155' : '#cbd5e1' } },
      axisLabel: { color: isDark ? '#94a3b8' : '#64748b', fontSize: 10 },
      splitLine: { show: false },
    },
    yAxis: {
      type: 'value',
      name: yAxisName,
      nameTextStyle: { color: isDark ? '#94a3b8' : '#64748b', fontSize: 10 },
      max: yMax,
      min: 0,
      axisLine: { show: false },
      axisLabel: { color: isDark ? '#94a3b8' : '#64748b', fontSize: 10 },
      splitLine: { lineStyle: { color: isDark ? '#1e293b' : '#f1f5f9' } },
    },
    series: seriesConfig,
  };

  historyChartInstance.setOption(option);
};

watch(historyTimeRange, () => {
  fetchHistoryData();
});

watch(historyActiveMetric, () => {
  renderHistoryChart();
});

// -----------------------------------------------------------------------------
// Sync Remote Hosts Modal
// -----------------------------------------------------------------------------
const showSyncModal = ref(false);
const remoteHostsList = ref<RemoteHostItem[]>([]);
const selectedSyncHosts = ref<string[]>([]);
const loadingRemoteHosts = ref(false);
const syncing = ref(false);

const fetchRemoteHostsList = async () => {
  try {
    const res = await axios.get('/api/v1/remote-host');
    if (res.data?.data) {
      remoteHostsList.value = res.data.data;
    }
  } catch (err: any) {
    // silent
  }
};

const openSyncModal = async () => {
  showSyncModal.value = true;
  loadingRemoteHosts.value = true;
  selectedSyncHosts.value = [];
  try {
    await fetchRemoteHostsList();
    selectedSyncHosts.value = remoteHostsList.value.map((h) => h.id);
  } catch (err: any) {
    showNotice(err.response?.data?.error || 'Failed to fetch remote hosts', 'error');
  } finally {
    loadingRemoteHosts.value = false;
  }
};

const executeSync = async () => {
  syncing.value = true;
  try {
    const res = await axios.post('/api/v1/monitoring/instances/sync-remote-hosts', {
      hostIds: selectedSyncHosts.value,
    });
    if (res.data?.success) {
      showNotice(`Successfully synchronized ${res.data.count || 0} host(s)`);
      showSyncModal.value = false;
      await fetchInstances();
      await fetchGroups();
    }
  } catch (err: any) {
    showNotice(err.response?.data?.error || 'Failed to sync remote hosts', 'error');
  } finally {
    syncing.value = false;
  }
};

// -----------------------------------------------------------------------------
// Share Wallboard / Embed Modal Logic (for Slideshow & Wallboard Displays)
// -----------------------------------------------------------------------------
const showEmbedModal = ref(false);
const shareType = ref<'servers' | 'containers'>('servers');
const shareSelectionMode = ref<'all' | 'specific' | 'group'>('all');
const selectedShareServerIds = ref<string[]>([]);
const selectedShareContainerIds = ref<string[]>([]);
const shareGroup = ref<string>('all');
const shareRefresh = ref<number>(10);
const shareTheme = ref<'auto' | 'dark' | 'light'>('auto');
const shareTitle = ref<string>('');
const shareIncludeToken = ref<boolean>(true);
const shareItemSearch = ref<string>('');
const addingToSlideShow = ref<boolean>(false);
const copySuccess = ref<boolean>(false);

const openEmbedModal = () => {
  shareType.value = activeTab.value;
  shareSelectionMode.value = 'all';
  selectedShareServerIds.value = instances.value.map((i) => i.id);
  selectedShareContainerIds.value = dockerContainers.value.map((c) => c.id || c.containerId);
  shareGroup.value = 'all';
  shareRefresh.value = 10;
  shareTheme.value = 'auto';
  shareTitle.value = activeTab.value === 'servers' ? 'Infrastructure Telemetry' : 'Container Fleet Telemetry';
  shareIncludeToken.value = true;
  shareItemSearch.value = '';
  showEmbedModal.value = true;
};

const generatedEmbedUrl = computed(() => {
  if (typeof window === 'undefined') return '';
  const origin = window.location.origin;
  const params = new URLSearchParams();

  params.set('type', shareType.value);

  if (shareSelectionMode.value === 'specific') {
    const ids = shareType.value === 'servers' ? selectedShareServerIds.value : selectedShareContainerIds.value;
    if (ids.length > 0) {
      params.set('ids', ids.join(','));
    }
  } else if (shareSelectionMode.value === 'group' && shareGroup.value && shareGroup.value !== 'all') {
    params.set('group', shareGroup.value);
  }

  if (shareRefresh.value && shareRefresh.value !== 10) {
    params.set('refresh', shareRefresh.value.toString());
  }

  if (shareTheme.value && shareTheme.value !== 'auto') {
    params.set('theme', shareTheme.value);
  }

  if (shareTitle.value.trim()) {
    params.set('title', shareTitle.value.trim());
  }

  if (shareIncludeToken.value && authStore.token) {
    params.set('token', authStore.token);
  }

  return `${origin}/monitoring-embed?${params.toString()}`;
});

const filteredShareServers = computed(() => {
  if (!shareItemSearch.value.trim()) return instances.value;
  const q = shareItemSearch.value.trim().toLowerCase();
  return instances.value.filter(
    (i) =>
      i.name.toLowerCase().includes(q) ||
      i.host.toLowerCase().includes(q) ||
      (i.ipAddress && i.ipAddress.toLowerCase().includes(q)) ||
      (i.groupName && i.groupName.toLowerCase().includes(q)),
  );
});

const filteredShareContainers = computed(() => {
  if (!shareItemSearch.value.trim()) return dockerContainers.value;
  const q = shareItemSearch.value.trim().toLowerCase();
  return dockerContainers.value.filter(
    (c) =>
      c.containerName.toLowerCase().includes(q) ||
      c.imageName.toLowerCase().includes(q) ||
      c.hostname.toLowerCase().includes(q) ||
      c.ipAddress.toLowerCase().includes(q),
  );
});

const copyEmbedUrl = async () => {
  try {
    await navigator.clipboard.writeText(generatedEmbedUrl.value);
    copySuccess.value = true;
    showNotice('Embed URL copied to clipboard!', 'success');
    setTimeout(() => {
      copySuccess.value = false;
    }, 2500);
  } catch {
    showNotice('Failed to copy URL to clipboard', 'error');
  }
};

const openEmbedPreview = () => {
  window.open(generatedEmbedUrl.value, '_blank');
};

const addEmbedToSlideShow = async () => {
  addingToSlideShow.value = true;
  try {
    const slideName =
      shareTitle.value.trim() || (shareType.value === 'servers' ? 'Server Telemetry' : 'Container Telemetry');
    const payload = {
      id: `embed-mon-${Date.now()}`,
      name: slideName,
      description: generatedEmbedUrl.value,
      interval: shareRefresh.value > 0 ? shareRefresh.value : 15,
      mode: 'embed',
      panels: {
        url: generatedEmbedUrl.value,
        zoom: 100,
        isActive: true,
      },
    };
    const res = await axios.post('/api/v1/monitoring-views', payload);
    if (res.data?.success) {
      showNotice('Added to Slide Show successfully! You can view it in the Slide Show menu.', 'success');
      showEmbedModal.value = false;
    }
  } catch (err: any) {
    showNotice(err.response?.data?.error || 'Failed to add to Slide Show', 'error');
  } finally {
    addingToSlideShow.value = false;
  }
};

const toggleSelectAllShareServers = () => {
  if (selectedShareServerIds.value.length === instances.value.length) {
    selectedShareServerIds.value = [];
  } else {
    selectedShareServerIds.value = instances.value.map((i) => i.id);
  }
};

const toggleSelectAllShareContainers = () => {
  if (selectedShareContainerIds.value.length === dockerContainers.value.length) {
    selectedShareContainerIds.value = [];
  } else {
    selectedShareContainerIds.value = dockerContainers.value.map((c) => c.id || c.containerId);
  }
};

// -----------------------------------------------------------------------------
// Remote Host Auto-Fill on Selection
// -----------------------------------------------------------------------------
const onRemoteHostSelect = (hostId: string) => {
  if (!hostId) return;
  const found = remoteHostsList.value.find((h) => h.id === hostId);
  if (found) {
    if (!instanceForm.value.name || !isEditing.value) {
      instanceForm.value.name = found.name;
    }
    if (!instanceForm.value.ipAddress || !isEditing.value) {
      instanceForm.value.ipAddress = found.host;
    }
    if (!instanceForm.value.host || !isEditing.value) {
      instanceForm.value.host = found.host;
    }
    if ((!instanceForm.value.groupName || instanceForm.value.groupName === 'Default') && found.groupName) {
      instanceForm.value.groupName = found.groupName;
    }
    if (found.port) {
      instanceForm.value.sshPort = found.port;
    }
    if (found.username) {
      instanceForm.value.sshUser = found.username;
    }
    if (found.authType) {
      instanceForm.value.sshAuthType = (found.authType as any) || 'password';
    }
  }
};

// Instance type labels shared by the table and the edit form
const normalizeInstanceType = (type?: string): string => {
  const t = (type || '').toLowerCase();
  if (t === 'vm-windows' || t === 'windows') return 'vm-windows';
  if (t === 'docker') return 'docker';
  return 'vm-linux';
};

const instanceTypeLabel = (type?: string): string => {
  switch (normalizeInstanceType(type)) {
    case 'vm-windows':
      return 'VM Windows';
    case 'docker':
      return 'Docker Container';
    default:
      return 'VM Linux';
  }
};

// Determine whether an instance is collected via SSH or Prometheus
const isSshInstance = (inst: any): boolean => {
  if (!inst) return false;
  if (inst.metricSource === 'prometheus' || inst.metricSource === 'zabbix') return false;
  if (inst.metricSource === 'ssh') return true;
  if (
    inst.port === 8889 ||
    inst.port === 9100 ||
    (inst.prometheusTarget && String(inst.prometheusTarget).trim() !== '')
  )
    return false;
  if (inst.port === 22) return true;
  return !!inst.remoteHostId;
};

const zabbixHostsList = ref<Array<{ hostId: string; name: string; host: string; ip: string }>>([]);
const loadingZabbixHosts = ref(false);
const zabbixHostsError = ref('');
const selectedZabbixHostId = ref('');

const fetchZabbixHostsList = async () => {
  loadingZabbixHosts.value = true;
  zabbixHostsError.value = '';
  try {
    const res = await axios.get('/api/v1/monitoring/zabbix/hosts');
    if (res.data?.success && Array.isArray(res.data.data)) {
      zabbixHostsList.value = res.data.data;
    } else {
      zabbixHostsList.value = [];
      zabbixHostsError.value = res.data?.error || 'Failed to load Zabbix hosts';
    }
  } catch (err: any) {
    zabbixHostsList.value = [];
    zabbixHostsError.value = err.response?.data?.error || 'Failed to load Zabbix hosts';
  } finally {
    loadingZabbixHosts.value = false;
  }
};

const onZabbixHostPick = () => {
  const h = zabbixHostsList.value.find((x) => x.hostId === selectedZabbixHostId.value);
  if (!h) return;
  const address = (h.ip || h.host || '').trim();
  instanceForm.value.host = address;
  instanceForm.value.ipAddress = address;
  instanceForm.value.hostname = h.host || '';
  instanceForm.value.name = h.name || h.host || instanceForm.value.name;
};

// -----------------------------------------------------------------------------
// Add / Edit Manual Instance Modal
// -----------------------------------------------------------------------------
const showInstanceModal = ref(false);
const isEditing = ref(false);
const currentInstanceId = ref('');
const savingInstance = ref(false);
const showSshPassword = ref(false);
const instanceForm = ref({
  name: '',
  host: '',
  ipAddress: '',
  hostname: '',
  port: 8889,
  instanceType: 'vm-linux',
  groupName: 'Default',
  tags: '',
  prometheusTarget: '',
  remoteHostId: '',
  metricSource: 'ssh' as 'ssh' | 'prometheus' | 'zabbix',
  visibility: 'private',
  alertEnabled: true,
  notes: '',
  sshPort: 22,
  sshUser: 'root',
  sshAuthType: 'password' as 'password' | 'key',
  sshPassword: '',
  sshKey: '',
});

watch(
  () => instanceForm.value.metricSource,
  (source) => {
    if (source === 'zabbix' && zabbixHostsList.value.length === 0) {
      fetchZabbixHostsList();
    }
  },
);

const openCreateModal = async () => {
  isEditing.value = false;
  currentInstanceId.value = '';
  showSshPassword.value = false;
  selectedZabbixHostId.value = '';
  instanceForm.value = {
    name: '',
    host: '',
    ipAddress: '',
    hostname: '',
    port: 8889,
    instanceType: 'vm-linux',
    groupName: 'Default',
    tags: '',
    prometheusTarget: '',
    remoteHostId: '',
    metricSource: 'ssh',
    visibility: 'private',
    alertEnabled: true,
    notes: '',
    sshPort: 22,
    sshUser: 'root',
    sshAuthType: 'password',
    sshPassword: '',
    sshKey: '',
  };
  showInstanceModal.value = true;
  if (remoteHostsList.value.length === 0) {
    await fetchRemoteHostsList();
  }
};

const openEditModal = async (inst: MonitoringInstance) => {
  activeDropdownId.value = null;
  isEditing.value = true;
  currentInstanceId.value = inst.id;
  showSshPassword.value = false;

  let existingPort = inst.port || 22;
  let existingUser = 'root';
  let existingAuthType: 'password' | 'key' = 'password';

  if (remoteHostsList.value.length === 0) {
    await fetchRemoteHostsList();
  }

  if (inst.remoteHostId) {
    const rh = remoteHostsList.value.find((h) => h.id === inst.remoteHostId);
    if (rh) {
      existingPort = rh.port || inst.port || 22;
      existingUser = rh.username || 'root';
      existingAuthType = (rh.authType as any) || 'password';
    }
  }

  const isSsh = isSshInstance(inst);
  const source = (inst.metricSource as 'ssh' | 'prometheus' | 'zabbix') || (isSsh ? 'ssh' : 'prometheus');
  instanceForm.value = {
    name: inst.name,
    host: inst.host,
    ipAddress: inst.ipAddress || inst.host,
    hostname: inst.hostname || inst.liveMetrics?.detectedHostname || '',
    port: isSsh ? inst.port || existingPort || 22 : source === 'zabbix' ? inst.port || 10050 : inst.port || 8889,
    instanceType: normalizeInstanceType(inst.instanceType),
    groupName: inst.groupName || 'Default',
    tags: inst.tags ? inst.tags.join(', ') : '',
    prometheusTarget: source === 'prometheus' ? inst.prometheusTarget || '' : '',
    remoteHostId: isSsh ? inst.remoteHostId || '' : '',
    metricSource: source,
    visibility: inst.visibility || 'private',
    alertEnabled: inst.alertEnabled ?? true,
    notes: inst.notes || '',
    sshPort: isSsh ? inst.port || existingPort || 22 : existingPort,
    sshUser: existingUser,
    sshAuthType: existingAuthType,
    sshPassword: '',
    sshKey: '',
  };
  selectedZabbixHostId.value = '';
  if (source === 'zabbix') {
    if (zabbixHostsList.value.length === 0) {
      await fetchZabbixHostsList();
    }
    const match = zabbixHostsList.value.find((x) =>
      [x.ip, x.host, x.name].some((v) => v && [inst.ipAddress, inst.host, inst.name].includes(v)),
    );
    if (match) selectedZabbixHostId.value = match.hostId;
  }
  showInstanceModal.value = true;
};

const saveInstance = async () => {
  if (!instanceForm.value.host && instanceForm.value.ipAddress) {
    instanceForm.value.host = instanceForm.value.ipAddress.trim();
  }
  if (!instanceForm.value.ipAddress && instanceForm.value.host) {
    instanceForm.value.ipAddress = instanceForm.value.host.trim();
  }
  if (!instanceForm.value.name.trim() || !instanceForm.value.host.trim()) {
    showNotice('Name and Host / IP are required', 'error');
    return;
  }
  savingInstance.value = true;
  try {
    const isSsh = instanceForm.value.metricSource === 'ssh';
    const source = instanceForm.value.metricSource;
    const payload = {
      name: instanceForm.value.name.trim(),
      host: instanceForm.value.host.trim(),
      ipAddress: instanceForm.value.ipAddress.trim() || instanceForm.value.host.trim(),
      hostname: instanceForm.value.hostname.trim(),
      port: isSsh
        ? Number(instanceForm.value.sshPort) || Number(instanceForm.value.port) || 22
        : source === 'zabbix'
          ? 10050
          : Number(instanceForm.value.port) || 8889,
      instanceType: instanceForm.value.instanceType,
      groupName: instanceForm.value.groupName.trim() || 'Default',
      tags: instanceForm.value.tags
        ? instanceForm.value.tags
            .split(',')
            .map((t) => t.trim())
            .filter(Boolean)
        : [],
      prometheusTarget: source === 'prometheus' ? instanceForm.value.prometheusTarget.trim() : '',
      remoteHostId: isSsh ? instanceForm.value.remoteHostId || undefined : undefined,
      metricSource: source,
      sshPort: isSsh
        ? Number(instanceForm.value.sshPort) || Number(instanceForm.value.port) || 22
        : Number(instanceForm.value.sshPort) || 22,
      sshUsername: isSsh ? instanceForm.value.sshUser?.trim() || '' : '',
      sshAuthType: instanceForm.value.sshAuthType || 'password',
      sshPassword: instanceForm.value.sshPassword || '',
      sshKey: instanceForm.value.sshKey || '',
      visibility: instanceForm.value.visibility,
      alertEnabled: instanceForm.value.alertEnabled,
      notes: instanceForm.value.notes.trim(),
    };

    if (isEditing.value) {
      await axios.put(`/api/v1/monitoring/instances/${currentInstanceId.value}`, payload);
      showNotice('Instance updated successfully');
    } else {
      await axios.post('/api/v1/monitoring/instances', payload);
      showNotice('Instance created successfully');
    }

    showInstanceModal.value = false;
    await fetchInstances();
    await fetchGroups();
    // Poll triggered by save completes asynchronously; refresh shortly after to show live metrics
    setTimeout(() => fetchInstances(true), 1500);
  } catch (err: any) {
    showNotice(err.response?.data?.error || 'Failed to save instance', 'error');
  } finally {
    savingInstance.value = false;
  }
};

// -----------------------------------------------------------------------------
// Granular Sharing Modal (RBAC)
// -----------------------------------------------------------------------------
const showShareModal = ref(false);
const sharingInstance = ref<MonitoringInstance | null>(null);
const instanceShares = ref<ShareItem[]>([]);
const availableUsers = ref<UserOption[]>([]);
const selectedShareUser = ref<number | ''>('');
const selectedSharePerm = ref<'read' | 'manage'>('read');
const loadingShares = ref(false);
const sharingActionLoading = ref(false);

const openShareModal = async (inst: MonitoringInstance) => {
  activeDropdownId.value = null;
  sharingInstance.value = inst;
  showShareModal.value = true;
  loadingShares.value = true;
  try {
    const [sharesRes, usersRes] = await Promise.all([
      axios.get(`/api/v1/monitoring/instances/${inst.id}/shares`),
      axios.get('/api/v1/settings/users'),
    ]);
    if (sharesRes.data?.success) {
      instanceShares.value = sharesRes.data.data || [];
    }
    if (usersRes.data?.data) {
      availableUsers.value = usersRes.data.data;
    }
  } catch (err: any) {
    showNotice(err.response?.data?.error || 'Failed to load shares', 'error');
  } finally {
    loadingShares.value = false;
  }
};

const executeAddShare = async () => {
  if (!sharingInstance.value || !selectedShareUser.value) return;
  sharingActionLoading.value = true;
  try {
    await axios.post(`/api/v1/monitoring/instances/${sharingInstance.value.id}/shares`, {
      userId: selectedShareUser.value,
      permission: selectedSharePerm.value,
    });
    showNotice('Instance shared successfully');
    selectedShareUser.value = '';
    const res = await axios.get(`/api/v1/monitoring/instances/${sharingInstance.value.id}/shares`);
    if (res.data?.success) {
      instanceShares.value = res.data.data || [];
    }
  } catch (err: any) {
    showNotice(err.response?.data?.error || 'Failed to add share', 'error');
  } finally {
    sharingActionLoading.value = false;
  }
};

const executeRevokeShare = async (userId: number) => {
  if (!sharingInstance.value) return;
  try {
    await axios.delete(`/api/v1/monitoring/instances/${sharingInstance.value.id}/shares/${userId}`);
    showNotice('Share revoked');
    instanceShares.value = instanceShares.value.filter((s) => s.userId !== userId);
  } catch (err: any) {
    showNotice(err.response?.data?.error || 'Failed to revoke share', 'error');
  }
};

// -----------------------------------------------------------------------------
// HCP Standard Delete Modal
// -----------------------------------------------------------------------------
const showDeleteModal = ref(false);
const instanceToDelete = ref<MonitoringInstance | null>(null);
const deleting = ref(false);

const confirmDelete = (inst: MonitoringInstance) => {
  activeDropdownId.value = null;
  instanceToDelete.value = inst;
  showDeleteModal.value = true;
};

const executeDelete = async () => {
  if (!instanceToDelete.value) return;
  deleting.value = true;
  try {
    await axios.delete(`/api/v1/monitoring/instances/${instanceToDelete.value.id}`);
    showNotice(`Instance ${instanceToDelete.value.name} deleted`);
    showDeleteModal.value = false;
    instanceToDelete.value = null;
    await fetchInstances();
    await fetchGroups();
  } catch (err: any) {
    showNotice(err.response?.data?.error || 'Failed to delete instance', 'error');
  } finally {
    deleting.value = false;
  }
};

// Auto refresh interval handler (30s, 1m, 5m, 0/pause)
const setAutoRefresh = async (sec: number) => {
  autoRefreshInterval.value = sec;
  if (refreshTimer) {
    clearInterval(refreshTimer);
    refreshTimer = null;
  }
  if (sec > 0 && !document.hidden) {
    refreshTimer = setInterval(() => {
      if (document.hidden) return;
      // Smart tab-aware refresh: only poll the currently visible tab
      if (activeTab.value === 'servers') {
        fetchInstances(true);
      } else {
        fetchDockerContainers(false);
      }
      fetchEngineStatus();
    }, sec * 1000);

    // Sync interval with backend queue engine
    try {
      await axios.post('/api/v1/monitoring/instances/engine/interval', {
        interval: `${sec}s`,
      });
    } catch {
      // ignore
    }
  }
};

// Progress bar color helper (dynamically based on custom thresholds)
const getBarColor = (val: number | null | undefined) => {
  if (val === null || val === undefined) return 'bg-slate-700 dark:bg-slate-800';
  if (val >= criticalThreshold.value) return 'bg-rose-500';
  if (val >= warningThreshold.value) return 'bg-amber-500';
  return 'bg-emerald-500';
};

// Expandable rows state & helpers
const expandedRows = ref<Record<string, boolean>>({});

const toggleRowExpand = (id: string) => {
  expandedRows.value[id] = !expandedRows.value[id];
};

const isAllExpanded = computed(() => {
  if (paginatedTableInstances.value.length === 0) return false;
  return paginatedTableInstances.value.every((i) => !!expandedRows.value[i.id]);
});

const toggleExpandAll = () => {
  const next = !isAllExpanded.value;
  paginatedTableInstances.value.forEach((i) => {
    expandedRows.value[i.id] = next;
  });
};

const formatBytesGB = (bytes: number | null | undefined): string => {
  if (!bytes || bytes <= 0) return '0 GB';
  const gb = bytes / 1073741824;
  if (gb >= 1000) {
    return `${(gb / 1024).toFixed(2)} TB`;
  }
  return `${gb.toFixed(2)} GB`;
};

const getMemFreePct = (memPct: number | null | undefined): string => {
  if (memPct === null || memPct === undefined) return 'N/A';
  return `${Math.max(0, Math.min(100, +(100 - memPct).toFixed(1)))}%`;
};

// Returns nominal hardware spec size for display if close to standard physical modules (e.g. 16 GB, 32 GB)
const formatHardwareRam = (bytes: number | null | undefined): string => {
  if (!bytes || bytes <= 0) return '';
  const gb = bytes / (1024 * 1024 * 1024);
  const standardSizes = [1, 2, 4, 8, 16, 24, 32, 48, 64, 96, 128, 192, 256, 512, 1024];
  for (const size of standardSizes) {
    if (gb >= size * 0.88 && gb <= size * 1.05) {
      return `${size} GB`;
    }
  }
  return '';
};

// Returns nominal hardware disk drive capacity (e.g. 250 GB, 500 GB, 1 TB)
const formatHardwareDisk = (bytes: number | null | undefined): string => {
  if (!bytes || bytes <= 0) return '';
  const gb = bytes / (1024 * 1024 * 1024);
  const standardDisks = [
    20, 25, 30, 40, 50, 60, 80, 100, 120, 128, 160, 240, 250, 256, 480, 500, 512, 960, 1000, 1024, 2000, 2048,
  ];
  for (const size of standardDisks) {
    const expectedGiB = (size * 1000 * 1000 * 1000) / (1024 * 1024 * 1024);
    if (gb >= expectedGiB * 0.88 && gb <= expectedGiB * 1.08) {
      return size >= 1000 ? `${(size / 1000).toFixed(0)} TB` : `${size} GB`;
    }
  }
  return '';
};

// -----------------------------------------------------------------------------
// Docker Containers Logic & Computeds
// -----------------------------------------------------------------------------
const fetchDockerContainers = async (showLoading = false) => {
  if (showLoading) loadingContainers.value = true;
  try {
    const res = await axios.get('/api/v1/monitoring/containers');
    if (res.data?.success) {
      dockerContainers.value = res.data.data || [];
    }
  } catch (err: any) {
    console.error('Failed to fetch docker containers:', err);
  } finally {
    loadingContainers.value = false;
  }
};

const containerHosts = computed(() => {
  const hosts = new Set<string>();
  for (const c of dockerContainers.value) {
    if (c.hostname) hosts.add(c.hostname);
  }
  return Array.from(hosts).sort();
});

const filteredContainers = computed(() => {
  let list = dockerContainers.value;

  if (containerHostFilter.value !== 'ALL') {
    list = list.filter((c) => c.hostname === containerHostFilter.value || c.ipAddress === containerHostFilter.value);
  }

  const q = containerSearch.value.trim().toLowerCase();
  if (q) {
    list = list.filter(
      (c) =>
        c.containerName.toLowerCase().includes(q) ||
        c.imageName.toLowerCase().includes(q) ||
        c.hostname.toLowerCase().includes(q) ||
        c.ipAddress.toLowerCase().includes(q) ||
        c.containerId.toLowerCase().includes(q) ||
        (c.containerHostname && c.containerHostname.toLowerCase().includes(q)),
    );
  }

  return [...list].sort((a, b) => {
    let diff = 0;
    if (containerSortBy.value === 'usage') {
      const usageA = Math.max(a.cpuPct ?? 0, a.memPct ?? 0);
      const usageB = Math.max(b.cpuPct ?? 0, b.memPct ?? 0);
      const tierA = usageA >= criticalThreshold.value ? 0 : usageA >= warningThreshold.value ? 1 : 2;
      const tierB = usageB >= criticalThreshold.value ? 0 : usageB >= warningThreshold.value ? 1 : 2;
      if (tierA !== tierB) {
        diff = tierB - tierA; // inverted by desc
      } else {
        diff = usageA - usageB;
      }
    } else if (containerSortBy.value === 'cpu') {
      diff = (a.cpuPct ?? 0) - (b.cpuPct ?? 0);
    } else if (containerSortBy.value === 'mem') {
      diff = (a.memPct ?? 0) - (b.memPct ?? 0);
    } else if (containerSortBy.value === 'host') {
      diff = a.hostname.localeCompare(b.hostname);
    } else {
      diff = a.containerName.localeCompare(b.containerName);
    }
    return containerSortDir.value === 'desc' ? -diff : diff;
  });
});

const containerStats = computed(() => {
  const total = dockerContainers.value.length;
  let maxCpu = 0;
  let maxMem = 0;
  let totalMemUsed = 0;
  const hosts = new Set<string>();

  for (const c of dockerContainers.value) {
    if (c.hostname) hosts.add(c.hostname);
    if ((c.cpuPct ?? 0) > maxCpu) maxCpu = c.cpuPct ?? 0;
    if ((c.memPct ?? 0) > maxMem) maxMem = c.memPct ?? 0;
    totalMemUsed += c.memUsageBytes;
  }

  return {
    total,
    hostsCount: hosts.size,
    maxCpu: maxCpu.toFixed(1),
    maxMem: maxMem.toFixed(1),
    totalMemHuman: formatBytesHuman(totalMemUsed),
  };
});

const CONTAINER_GRID_PAGE_SIZE = 9;
const containerGridPage = ref(1);
const containerGridTotalPages = computed(() =>
  Math.max(1, Math.ceil(filteredContainers.value.length / CONTAINER_GRID_PAGE_SIZE)),
);
const paginatedGridContainers = computed(() => {
  const start = (containerGridPage.value - 1) * CONTAINER_GRID_PAGE_SIZE;
  return filteredContainers.value.slice(start, start + CONTAINER_GRID_PAGE_SIZE);
});

const CONTAINER_TABLE_PAGE_SIZE = 12;
const containerTablePage = ref(1);
const containerTableTotalPages = computed(() =>
  Math.max(1, Math.ceil(filteredContainers.value.length / CONTAINER_TABLE_PAGE_SIZE)),
);
const paginatedTableContainers = computed(() => {
  const start = (containerTablePage.value - 1) * CONTAINER_TABLE_PAGE_SIZE;
  return filteredContainers.value.slice(start, start + CONTAINER_TABLE_PAGE_SIZE);
});

watch([containerSearch, containerHostFilter, containerSortBy, containerSortDir], () => {
  containerGridPage.value = 1;
  containerTablePage.value = 1;
});

const formatBytesHuman = (bytes: number | null | undefined): string => {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let b = bytes;
  let u = 0;
  while (b >= 1024 && u < units.length - 1) {
    b /= 1024;
    u++;
  }
  return `${b.toFixed(u === 0 ? 0 : u >= 2 ? 1 : 0)} ${units[u]}`;
};

const formatRateMB = (mbVal: number | null | undefined): string => {
  if (mbVal === null || mbVal === undefined || mbVal <= 0 || isNaN(mbVal)) return '0 B/s';
  const bytesSec = mbVal * 1024 * 1024;
  if (bytesSec < 1024) return `${bytesSec.toFixed(0)} B/s`;
  if (bytesSec < 1024 * 1024) return `${(bytesSec / 1024).toFixed(1)} KB/s`;
  if (bytesSec < 1024 * 1024 * 1024) return `${(bytesSec / (1024 * 1024)).toFixed(2)} MB/s`;
  return `${(bytesSec / (1024 * 1024 * 1024)).toFixed(2)} GB/s`;
};

const formatRateBits = (mbVal: number | null | undefined): string => {
  if (mbVal === null || mbVal === undefined || mbVal <= 0 || isNaN(mbVal)) return '0 bps';
  const bitsSec = mbVal * 1024 * 1024 * 8;
  if (bitsSec < 1000) return `${bitsSec.toFixed(0)} bps`;
  if (bitsSec < 1000 * 1000) return `${(bitsSec / 1000).toFixed(1)} Kbps`;
  if (bitsSec < 1000 * 1000 * 1000) return `${(bitsSec / (1000 * 1000)).toFixed(2)} Mbps`;
  return `${(bitsSec / (1000 * 1000 * 1000)).toFixed(2)} Gbps`;
};

// Close dropdown on outside click
const handleClickOutside = (e: MouseEvent) => {
  const target = e.target as HTMLElement;
  if (!target.closest('.dropdown-container')) {
    activeDropdownId.value = null;
  }
};

// Visibility change listener: pause polling when browser tab is inactive/hidden, resume on return
const handleVisibilityChange = () => {
  if (document.hidden) {
    if (refreshTimer) {
      clearInterval(refreshTimer);
      refreshTimer = null;
    }
  } else {
    // When tab becomes visible again, refresh active tab and resume polling
    if (activeTab.value === 'servers') {
      fetchInstances(true);
    } else {
      fetchDockerContainers(false);
    }
    fetchEngineStatus();
    setAutoRefresh(autoRefreshInterval.value);
  }
};

// Immediate fetch when user switches tabs (if transitioning between servers/containers)
watch(activeTab, (newTab) => {
  if (newTab === 'servers') {
    fetchInstances(true);
  } else if (newTab === 'containers') {
    fetchDockerContainers(false);
  }
});

onMounted(async () => {
  document.addEventListener('click', handleClickOutside);
  document.addEventListener('visibilitychange', handleVisibilityChange);
  await Promise.all([fetchInstances(), fetchDockerContainers(true), fetchGroups(), fetchEngineStatus()]);
  setAutoRefresh(autoRefreshInterval.value);
});

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside);
  document.removeEventListener('visibilitychange', handleVisibilityChange);
  if (refreshTimer) clearInterval(refreshTimer);
  if (historyChartInstance) historyChartInstance.dispose();
});
</script>

<template>
  <div class="monitoring-workspace space-y-6 max-w-[1600px] min-w-0 w-full mx-auto font-sans">
    <!-- Notification Banner (Auto-dismiss 3s, Teleported to body to eliminate space-y layout shift) -->
    <Teleport to="body">
      <transition
        enter-active-class="transition duration-200 ease-out"
        enter-from-class="opacity-0 -translate-y-2 scale-95"
        enter-to-class="opacity-100 translate-y-0 scale-100"
        leave-active-class="transition duration-150 ease-in"
        leave-from-class="opacity-100 translate-y-0 scale-100"
        leave-to-class="opacity-0 -translate-y-2 scale-95"
      >
        <div
          v-if="notification"
          class="fixed top-5 right-3.5 max-w-[calc(100vw-1.75rem)] sm:right-5 z-[9999] flex items-center gap-2.5 px-4 py-3 rounded-xl shadow-2xl text-xs font-semibold border pointer-events-auto"
          :class="
            notification.type === 'success'
              ? 'bg-emerald-50 dark:bg-[#0a2318] border-emerald-500/40 text-emerald-800 dark:text-emerald-300 shadow-emerald-950/10'
              : 'bg-rose-50 dark:bg-[#250d12] border-rose-500/40 text-rose-800 dark:text-rose-300 shadow-rose-950/10'
          "
        >
          <Check
            v-if="notification.type === 'success'"
            class="w-4 h-4 shrink-0 text-emerald-600 dark:text-emerald-400"
          />
          <AlertCircle v-else class="w-4 h-4 shrink-0 text-rose-600 dark:text-rose-400" />
          <span>{{ notification.text }}</span>
        </div>
      </transition>
    </Teleport>

    <!-- Header (AGENTS.md compliant: No Icon on Title, Clean Pure Text) -->
    <div
      class="flex flex-col xl:flex-row xl:items-center justify-between gap-4 border-b border-slate-200 dark:border-[#1b2234] pb-4"
    >
      <div>
        <div class="flex items-center gap-2">
          <InfoButton
            title="Monitoring Instances"
            description="Real-time resource metrics from OpenTelemetry & Prometheus for hosts and containers."
          />
          <h1 class="text-xl font-bold text-slate-900 dark:text-white tracking-tight">Monitoring Instances</h1>
        </div>
        <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
          Real-time resource metrics from OpenTelemetry &amp; Prometheus for hosts and containers.
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <!-- Monitoring Settings (Global: Auto-refresh & Alert Thresholds) -->
        <button
          @click="openSettingsModal"
          class="flex items-center gap-1.5 px-3 py-1.5 bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] hover:bg-slate-50 dark:hover:bg-[#161c2d] text-slate-700 dark:text-slate-300 text-xs font-medium rounded-lg transition cursor-pointer"
          title="Configure auto-refresh polling rate and alert thresholds"
        >
          <Settings class="w-3.5 h-3.5 text-slate-400" />
          <span>Settings</span>
        </button>

        <!-- Refresh Button (Instant queue trigger) -->
        <button
          @click="triggerPollNow"
          :disabled="loading || refreshing"
          class="flex items-center gap-1.5 px-3 py-1.5 bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] hover:bg-slate-50 dark:hover:bg-[#161c2d] text-slate-700 dark:text-slate-300 text-xs font-medium rounded-lg transition cursor-pointer disabled:opacity-50"
          title="Queue Prometheus metric poll now"
        >
          <RefreshCw class="w-3.5 h-3.5 text-slate-400" :class="{ 'animate-spin': refreshing || loading }" />
          <span>{{ refreshing ? 'Polling...' : 'Refresh' }}</span>
        </button>

        <!-- Sync Remote Hosts -->
        <button
          v-if="activeTab === 'servers' && authStore.can('monitoring_instances', 'manage')"
          @click="openSyncModal"
          class="flex items-center gap-1.5 px-3 py-1.5 bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] hover:bg-slate-50 dark:hover:bg-[#161c2d] text-slate-700 dark:text-slate-300 text-xs font-medium rounded-lg transition cursor-pointer"
        >
          <Server class="w-3.5 h-3.5 text-slate-400" />
          <span>Sync Remote Hosts</span>
        </button>

        <!-- Share / Wallboard Embed URL -->
        <button
          @click="openEmbedModal"
          class="flex items-center gap-1.5 px-3 py-1.5 bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] hover:bg-slate-50 dark:hover:bg-[#161c2d] text-slate-700 dark:text-slate-300 text-xs font-medium rounded-lg transition cursor-pointer"
          title="Share customizable wallboard view or add to Slide Show"
        >
          <Share2 class="w-3.5 h-3.5 text-slate-400" />
          <span>Share View</span>
        </button>

        <!-- Add Manual Host -->
        <button
          v-if="activeTab === 'servers' && authStore.can('monitoring_instances', 'manage')"
          @click="openCreateModal"
          class="flex items-center gap-1.5 px-3.5 py-1.5 bg-blue-600 hover:bg-blue-500 text-white text-xs font-semibold rounded-lg shadow-sm transition cursor-pointer"
        >
          <Plus class="w-3.5 h-3.5" />
          <span>Add Host</span>
        </button>
      </div>
    </div>

    <!-- Navigation Tabs: Server vs Container Docker -->
    <div
      class="flex flex-wrap items-center gap-2.5 border-b border-slate-200 dark:border-[#1b2234] pb-3 text-xs"
      role="tablist"
    >
      <button
        role="tab"
        :aria-selected="activeTab === 'servers'"
        @click="activeTab = 'servers'"
        :class="[
          'px-4 py-2 rounded-xl font-semibold transition flex items-center gap-2 cursor-pointer',
          activeTab === 'servers'
            ? 'bg-[#4274D9] text-white border border-[#4274D9] shadow-sm font-bold'
            : 'text-slate-700 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800/40 border border-slate-200 dark:border-[#1b2234] bg-white dark:bg-[#111624]',
        ]"
      >
        <Server class="w-3.5 h-3.5" />
        <span>Server ({{ instances.length }})</span>
      </button>

      <button
        role="tab"
        :aria-selected="activeTab === 'containers'"
        @click="activeTab = 'containers'"
        :class="[
          'px-4 py-2 rounded-xl font-semibold transition flex items-center gap-2 cursor-pointer',
          activeTab === 'containers'
            ? 'bg-[#4274D9] text-white border border-[#4274D9] shadow-sm font-bold'
            : 'text-slate-700 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800/40 border border-slate-200 dark:border-[#1b2234] bg-white dark:bg-[#111624]',
        ]"
      >
        <Layers class="w-3.5 h-3.5" />
        <span>Container Docker ({{ dockerContainers.length }})</span>
      </button>
    </div>

    <!-- ===================================================================== -->
    <!-- TAB 1: SERVER (HOSTS) MONITORING                                      -->
    <!-- ===================================================================== -->
    <div v-if="activeTab === 'servers'" class="space-y-6 mt-6 animate-in fade-in duration-150">
      <!-- Toolbar: Queue engine status, Instant Search, Filters & View Switcher -->
      <div
        class="flex flex-col 2xl:flex-row items-stretch 2xl:items-center justify-between gap-3 bg-slate-50/80 dark:bg-[#0d121f] p-3 rounded-xl border border-slate-200/80 dark:border-[#1b2234]"
      >
        <div class="flex flex-wrap items-center gap-2 text-xs text-slate-500 dark:text-slate-400 font-medium">
          <div class="flex items-center gap-1.5">
            <span class="w-2 h-2 rounded-full bg-emerald-500 animate-pulse"></span>
            <span
              >Queue Engine:
              <strong>{{
                autoRefreshInterval === 0
                  ? 'Paused'
                  : autoRefreshInterval < 60
                    ? `${autoRefreshInterval}s`
                    : `${autoRefreshInterval / 60}m`
              }}</strong></span
            >
          </div>
          <span class="text-slate-300 dark:text-slate-600">•</span>
          <span
            >Cached: <strong>{{ instances.length }} devices</strong></span
          >
          <template v-if="lastPolledHuman">
            <span class="text-slate-300 dark:text-slate-600">•</span>
            <span
              >Last polled: <strong>{{ lastPolledHuman }}</strong></span
            >
          </template>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <!-- Search filter -->
          <div class="relative min-w-0 w-full sm:w-48">
            <Search class="w-3.5 h-3.5 text-slate-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
            <input
              v-model="searchQuery"
              type="text"
              placeholder="Filter..."
              class="w-full pl-8 pr-3 py-1.5 text-xs bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-800 dark:text-slate-200 placeholder-slate-400 focus:outline-none focus:border-blue-500 transition"
            />
          </div>

          <!-- Group Filter -->
          <select
            v-model="selectedGroup"
            @change="fetchInstances(false)"
            class="px-2.5 py-1.5 text-xs bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-700 dark:text-slate-300 focus:outline-none focus:border-blue-500 transition cursor-pointer"
          >
            <option value="all">All Groups</option>
            <option v-for="g in groups" :key="g" :value="g">{{ g }}</option>
          </select>

          <!-- Tag Filter -->
          <select
            v-if="availableTags.length > 0"
            v-model="selectedTag"
            @change="fetchInstances(false)"
            class="px-2.5 py-1.5 text-xs bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-700 dark:text-slate-300 focus:outline-none focus:border-blue-500 transition cursor-pointer"
          >
            <option value="all">All Tags</option>
            <option v-for="t in availableTags" :key="t" :value="t">{{ t }}</option>
          </select>

          <!-- Grid vs List View Toggle -->
          <div
            class="flex items-center bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-lg p-0.5"
          >
            <button
              @click="viewMode = 'grid'"
              :class="
                viewMode === 'grid'
                  ? 'bg-slate-100 dark:bg-[#1c2438] text-slate-900 dark:text-white font-semibold'
                  : 'text-slate-400 hover:text-slate-600 dark:hover:text-slate-300'
              "
              class="p-1 rounded cursor-pointer transition"
              title="Grid View"
            >
              <LayoutGrid class="w-3.5 h-3.5" />
            </button>
            <button
              @click="viewMode = 'list'"
              :class="
                viewMode === 'list'
                  ? 'bg-slate-100 dark:bg-[#1c2438] text-slate-900 dark:text-white font-semibold'
                  : 'text-slate-400 hover:text-slate-600 dark:hover:text-slate-300'
              "
              class="p-1 rounded cursor-pointer transition"
              title="List View"
            >
              <List class="w-3.5 h-3.5" />
            </button>
          </div>
        </div>
      </div>

      <!-- Empty State -->
      <div
        v-if="!loading && filteredInstances.length === 0"
        class="text-center py-16 bg-white dark:bg-[#111624] border border-dashed border-slate-200 dark:border-[#1f283d] rounded-2xl"
      >
        <Server class="w-10 h-10 text-slate-400 mx-auto mb-3 opacity-60" />
        <h3 class="text-sm font-bold text-slate-800 dark:text-slate-200">No Monitored Instances Found</h3>
        <p class="text-xs text-slate-500 dark:text-slate-400 mt-1 max-w-sm mx-auto">
          Add devices manually or synchronize existing hosts from the Remote Server / Remote Host configs.
        </p>
        <div class="flex items-center justify-center gap-2 mt-4">
          <button
            v-if="authStore.can('monitoring_instances', 'manage')"
            @click="openSyncModal"
            class="px-3 py-1.5 text-xs font-semibold bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-700 dark:text-slate-200 hover:bg-slate-50 cursor-pointer"
          >
            Sync Remote Hosts
          </button>
          <button
            v-if="authStore.can('monitoring_instances', 'manage')"
            @click="openCreateModal"
            class="px-3.5 py-1.5 text-xs font-semibold bg-blue-600 hover:bg-blue-500 text-white rounded-lg cursor-pointer"
          >
            Add Host
          </button>
        </div>
      </div>

      <!-- ===================================================================== -->
      <!-- VIEW 1: GRID / CARD VIEW (Replicating User Screenshot 1)               -->
      <!-- ===================================================================== -->
      <div v-else-if="viewMode === 'grid'" class="space-y-4">
        <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          <div
            v-for="inst in paginatedGridInstances"
            :key="inst.id"
            class="bg-white dark:bg-[#111624] border rounded-xl p-4 shadow-sm hover:border-slate-300 dark:hover:border-slate-700 transition space-y-3.5 relative"
            :class="
              getInstanceStatus(inst).severity === 'critical'
                ? 'border-rose-400 dark:border-rose-700/80 ring-1 ring-rose-500/20 shadow-rose-500/5'
                : getInstanceStatus(inst).severity === 'warning'
                  ? 'border-amber-400 dark:border-amber-700/80 ring-1 ring-amber-500/20 shadow-amber-500/5'
                  : 'border-slate-200 dark:border-[#1f283d]'
            "
          >
            <!-- Card Header -->
            <div class="flex items-center justify-between gap-2 border-b border-slate-100 dark:border-[#1b2234] pb-2.5">
              <div class="flex items-center gap-2 min-w-0">
                <!-- Status Dot (Green for online with OTel, Amber if up without OTel, Slate/Red if offline) -->
                <span
                  class="w-2.5 h-2.5 rounded-full shrink-0"
                  :class="
                    inst.liveMetrics?.isOnline
                      ? 'bg-emerald-500 shadow-xs shadow-emerald-500/50'
                      : inst.liveMetrics?.hasOtel
                        ? 'bg-rose-500'
                        : 'bg-slate-400'
                  "
                  :title="inst.liveMetrics?.isOnline ? 'Online (OpenTelemetry Reporting)' : 'Offline / No Telemetry'"
                ></span>

                <span class="text-sm font-bold text-slate-900 dark:text-white truncate" :title="inst.name">
                  {{ inst.name }}
                </span>

                <!-- SSH vs Prometheus Badge -->
                <span
                  v-if="isSshInstance(inst)"
                  class="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-sky-50 dark:bg-sky-950/60 text-sky-600 dark:text-sky-400 border border-sky-200 dark:border-sky-800/40 shrink-0"
                  title="Telemetry collected via SSH connection"
                >
                  SSH
                </span>
                <span
                  v-else-if="inst.metricSource === 'zabbix'"
                  class="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-violet-50 dark:bg-violet-950/60 text-violet-600 dark:text-violet-400 border border-violet-200 dark:border-violet-800/40 shrink-0"
                  title="Telemetry collected via Zabbix API"
                >
                  Zabbix
                </span>
                <span
                  v-else
                  class="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-emerald-50 dark:bg-emerald-950/60 text-emerald-600 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-800/40 shrink-0"
                  title="Telemetry collected via Prometheus"
                >
                  Prometheus
                </span>

                <!-- Priority Severity Status Badge -->
                <span
                  v-if="getInstanceStatus(inst).severity === 'critical'"
                  class="px-1.5 py-0.5 rounded text-[10px] font-bold bg-rose-100 dark:bg-rose-950/80 text-rose-700 dark:text-rose-300 border border-rose-300/50 dark:border-rose-800/50 shrink-0"
                  :title="`Critical threshold exceeded on ${getInstanceStatus(inst).criticalResource?.toUpperCase()}${getInstanceStatus(inst).criticalMount ? ` [${getInstanceStatus(inst).criticalMount}]` : ''} (${getInstanceStatus(inst).maxUsage.toFixed(1)}%)`"
                >
                  CRITICAL
                </span>
                <span
                  v-else-if="getInstanceStatus(inst).severity === 'warning'"
                  class="px-1.5 py-0.5 rounded text-[10px] font-bold bg-amber-100 dark:bg-amber-950/80 text-amber-700 dark:text-amber-300 border border-amber-300/50 dark:border-amber-800/50 shrink-0"
                  :title="`Warning threshold exceeded on ${getInstanceStatus(inst).criticalResource?.toUpperCase()}${getInstanceStatus(inst).criticalMount ? ` [${getInstanceStatus(inst).criticalMount}]` : ''} (${getInstanceStatus(inst).maxUsage.toFixed(1)}%)`"
                >
                  WARNING
                </span>

                <span
                  v-if="inst.groupName"
                  class="px-1.5 py-0.5 rounded text-[10px] font-medium bg-slate-100 dark:bg-[#192236] text-slate-600 dark:text-slate-400 shrink-0"
                >
                  {{ inst.groupName }}
                </span>
              </div>

              <!-- Top Right Action Icons -->
              <div class="flex items-center gap-1 shrink-0 dropdown-container">
                <!-- Bell alert notification toggle -->
                <button
                  @click="toggleAlert(inst)"
                  class="p-1 rounded hover:bg-slate-100 dark:hover:bg-[#1a2337] transition cursor-pointer"
                  :title="inst.alertEnabled ? 'Alerts active (click to mute)' : 'Alerts muted (click to enable)'"
                >
                  <Bell
                    v-if="inst.alertEnabled"
                    class="w-3.5 h-3.5 text-slate-500 dark:text-slate-400 hover:text-slate-800 dark:hover:text-white"
                  />
                  <BellOff v-else class="w-3.5 h-3.5 text-slate-400 dark:text-slate-600 line-through" />
                </button>

                <!-- Three-dot Menu -->
                <div class="relative">
                  <button
                    @click="activeDropdownId = activeDropdownId === inst.id ? null : inst.id"
                    class="p-1 rounded hover:bg-slate-100 dark:hover:bg-[#1a2337] transition cursor-pointer"
                    title="Options"
                  >
                    <MoreHorizontal class="w-4 h-4 text-slate-400 hover:text-slate-700 dark:hover:text-white" />
                  </button>

                  <!-- Dropdown Menu -->
                  <div
                    v-if="activeDropdownId === inst.id"
                    class="absolute right-0 top-6 z-30 w-44 bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#222c42] rounded-xl shadow-xl py-1 text-xs text-slate-700 dark:text-slate-300 animate-in fade-in"
                  >
                    <!-- View History -->
                    <button
                      @click="openHistoryModal(inst)"
                      class="w-full flex items-center gap-2 px-3 py-1.5 hover:bg-slate-100 dark:hover:bg-[#1f283d] text-left cursor-pointer"
                    >
                      <History class="w-3.5 h-3.5 text-slate-400" />
                      <span>View History</span>
                    </button>

                    <!-- Fetch via SSH (if linked to Remote Host) -->
                    <button
                      v-if="inst.remoteHostId"
                      @click="fetchSSHMetrics(inst)"
                      :disabled="fetchingSshId === inst.id"
                      class="w-full flex items-center gap-2 px-3 py-1.5 hover:bg-slate-100 dark:hover:bg-[#1f283d] text-left cursor-pointer disabled:opacity-50"
                    >
                      <RefreshCw
                        class="w-3.5 h-3.5 text-slate-400"
                        :class="{ 'animate-spin': fetchingSshId === inst.id }"
                      />
                      <span>{{ fetchingSshId === inst.id ? 'Fetching SSH...' : 'Fetch via SSH' }}</span>
                    </button>

                    <!-- Manage Shares (Owner/Manager only) -->
                    <button
                      v-if="
                        inst.isOwner ||
                        inst.userPermission === 'manage' ||
                        authStore.user?.role?.toUpperCase() === 'ADMIN'
                      "
                      @click="openShareModal(inst)"
                      class="w-full flex items-center gap-2 px-3 py-1.5 hover:bg-slate-100 dark:hover:bg-[#1f283d] text-left cursor-pointer"
                    >
                      <Share2 class="w-3.5 h-3.5 text-slate-400" />
                      <span>Manage Shares ({{ inst.sharesCount }})</span>
                    </button>

                    <!-- Edit -->
                    <button
                      v-if="
                        inst.isOwner ||
                        inst.userPermission === 'manage' ||
                        authStore.user?.role?.toUpperCase() === 'ADMIN'
                      "
                      @click="openEditModal(inst)"
                      class="w-full flex items-center gap-2 px-3 py-1.5 hover:bg-slate-100 dark:hover:bg-[#1f283d] text-left cursor-pointer"
                    >
                      <Edit2 class="w-3.5 h-3.5 text-slate-400" />
                      <span>Edit Instance</span>
                    </button>

                    <!-- Delete -->
                    <button
                      v-if="
                        inst.isOwner ||
                        inst.userPermission === 'manage' ||
                        authStore.user?.role?.toUpperCase() === 'ADMIN'
                      "
                      @click="confirmDelete(inst)"
                      class="w-full flex items-center gap-2 px-3 py-1.5 hover:bg-rose-50 dark:hover:bg-rose-950/40 text-rose-600 dark:text-rose-400 text-left cursor-pointer"
                    >
                      <Trash2 class="w-3.5 h-3.5 text-rose-500" />
                      <span>Delete Instance</span>
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <!-- Hostname & IP Info Subheader (Separated) -->
            <div
              class="flex flex-wrap items-center gap-2 text-[11px] pb-1 border-b border-slate-100 dark:border-[#161d2d]"
            >
              <div class="flex items-center gap-1 font-mono">
                <span class="text-[10px] text-slate-400 uppercase tracking-wider">Host:</span>
                <span
                  class="text-slate-800 dark:text-slate-200 font-semibold truncate max-w-[120px]"
                  :title="inst.liveMetrics?.detectedHostname || inst.hostname || inst.host"
                >
                  {{
                    inst.liveMetrics?.detectedHostname ||
                    inst.hostname ||
                    (inst.host !== inst.ipAddress ? inst.host : 'N/A')
                  }}
                </span>
              </div>
              <span class="text-slate-300 dark:text-slate-700">•</span>
              <div class="flex items-center gap-1 font-mono">
                <span class="text-[10px] text-slate-400 uppercase tracking-wider">IP:</span>
                <span class="text-slate-600 dark:text-slate-300">
                  {{ inst.ipAddress || inst.host }}
                </span>
              </div>
            </div>

            <!-- Metrics Rows (Replicating exact card rows from Screenshot 1) -->
            <div class="space-y-2 text-xs">
              <!-- CPU Row -->
              <div
                class="flex items-center gap-2"
                :title="inst.liveMetrics?.cpuCount ? `${inst.liveMetrics.cpuCount} Logical vCPU Cores` : undefined"
              >
                <div class="flex items-center gap-1.5 w-20 shrink-0 text-slate-500 dark:text-slate-400">
                  <Cpu class="w-3.5 h-3.5 text-slate-400" />
                  <span>CPU:</span>
                </div>
                <div class="w-20 font-semibold text-slate-800 dark:text-slate-200 flex items-center gap-1">
                  <span>{{
                    inst.liveMetrics?.cpuPct !== null && inst.liveMetrics?.cpuPct !== undefined
                      ? `${inst.liveMetrics.cpuPct}%`
                      : 'N/A'
                  }}</span>
                  <span
                    v-if="inst.liveMetrics?.cpuCount"
                    class="text-[10px] text-slate-400 dark:text-slate-500 font-normal font-mono"
                    >({{ inst.liveMetrics.cpuCount }}c)</span
                  >
                </div>
                <!-- Progress Bar -->
                <div class="flex-1 bg-slate-100 dark:bg-[#1a2133] h-2 rounded-full overflow-hidden">
                  <div
                    class="h-full rounded-full transition-all duration-500"
                    :class="getBarColor(inst.liveMetrics?.cpuPct)"
                    :style="{ width: `${Math.min(100, Math.max(0, inst.liveMetrics?.cpuPct || 0))}%` }"
                  ></div>
                </div>
              </div>

              <!-- Memory Row -->
              <div
                class="flex items-center gap-2"
                :title="
                  inst.liveMetrics?.memTotalBytes
                    ? `Memory: ${(inst.liveMetrics.memUsedBytes / 1073741824).toFixed(1)} GB used of ${(inst.liveMetrics.memTotalBytes / 1073741824).toFixed(1)} GB usable${formatHardwareRam(inst.liveMetrics.memTotalBytes) ? ` (${formatHardwareRam(inst.liveMetrics.memTotalBytes)} spec)` : ''}`
                    : undefined
                "
              >
                <div class="flex items-center gap-1.5 w-20 shrink-0 text-slate-500 dark:text-slate-400">
                  <Layers class="w-3.5 h-3.5 text-slate-400" />
                  <span>Memory:</span>
                </div>
                <div class="w-20 font-semibold text-slate-800 dark:text-slate-200">
                  {{
                    inst.liveMetrics?.memPct !== null && inst.liveMetrics?.memPct !== undefined
                      ? `${inst.liveMetrics.memPct}%`
                      : 'N/A'
                  }}
                </div>
                <!-- Progress Bar -->
                <div class="flex-1 bg-slate-100 dark:bg-[#1a2133] h-2 rounded-full overflow-hidden">
                  <div
                    class="h-full rounded-full transition-all duration-500"
                    :class="getBarColor(inst.liveMetrics?.memPct)"
                    :style="{ width: `${Math.min(100, Math.max(0, inst.liveMetrics?.memPct || 0))}%` }"
                  ></div>
                </div>
              </div>

              <!-- Disk Row (Overall Storage) -->
              <div
                class="flex items-center gap-2"
                :title="
                  getOverallDisk(inst).totalBytes > 0
                    ? `Storage: ${(getOverallDisk(inst).usedBytes / 1073741824).toFixed(1)} GB used of ${(getOverallDisk(inst).totalBytes / 1073741824).toFixed(1)} GB usable${formatHardwareDisk(getOverallDisk(inst).totalBytes) ? ` (${formatHardwareDisk(getOverallDisk(inst).totalBytes)} spec)` : ''}`
                    : undefined
                "
              >
                <div class="flex items-center gap-1.5 w-20 shrink-0 text-slate-500 dark:text-slate-400">
                  <HardDrive class="w-3.5 h-3.5 text-slate-400" />
                  <span>Disk:</span>
                </div>
                <div class="w-20 font-semibold text-slate-800 dark:text-slate-200">
                  {{ getOverallDisk(inst).pct !== null ? `${getOverallDisk(inst).pct}%` : 'N/A' }}
                </div>
                <!-- Progress Bar -->
                <div class="flex-1 bg-slate-100 dark:bg-[#1a2133] h-2 rounded-full overflow-hidden">
                  <div
                    class="h-full rounded-full transition-all duration-500"
                    :class="getBarColor(getOverallDisk(inst).pct)"
                    :style="{ width: `${Math.min(100, Math.max(0, getOverallDisk(inst).pct || 0))}%` }"
                  ></div>
                </div>
              </div>

              <!-- GPU Row -->
              <div class="flex items-center gap-2">
                <div class="flex items-center gap-1.5 w-20 shrink-0 text-slate-500 dark:text-slate-400">
                  <Monitor class="w-3.5 h-3.5 text-slate-400" />
                  <span>GPU:</span>
                </div>
                <div class="w-16 font-semibold text-slate-800 dark:text-slate-200">
                  {{
                    inst.liveMetrics?.gpuUsagePct !== null && inst.liveMetrics?.gpuUsagePct !== undefined
                      ? `${inst.liveMetrics.gpuUsagePct}%`
                      : '0.0%'
                  }}
                </div>
                <!-- Progress Bar -->
                <div class="flex-1 bg-slate-100 dark:bg-[#1a2133] h-2 rounded-full overflow-hidden">
                  <div
                    class="h-full rounded-full transition-all duration-500"
                    :class="getBarColor(inst.liveMetrics?.gpuUsagePct || 0)"
                    :style="{ width: `${Math.min(100, Math.max(0, inst.liveMetrics?.gpuUsagePct || 0))}%` }"
                  ></div>
                </div>
              </div>

              <!-- Net RX Row -->
              <div class="flex items-center gap-2">
                <div class="flex items-center gap-1.5 w-14 shrink-0 text-slate-500 dark:text-slate-400">
                  <ArrowDown class="w-3.5 h-3.5 text-slate-400" />
                  <span>RX:</span>
                </div>
                <div class="font-semibold font-mono text-xs text-slate-800 dark:text-slate-200">
                  {{ formatRateMB(inst.liveMetrics?.netDownloadMb) }}
                </div>
              </div>

              <!-- Net TX Row -->
              <div class="flex items-center gap-2">
                <div class="flex items-center gap-1.5 w-14 shrink-0 text-slate-500 dark:text-slate-400">
                  <ArrowUp class="w-3.5 h-3.5 text-slate-400" />
                  <span>TX:</span>
                </div>
                <div class="font-semibold font-mono text-xs text-slate-800 dark:text-slate-200">
                  {{ formatRateMB(inst.liveMetrics?.netUploadMb) }}
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Grid View Pagination Bar (Only when instances exceed 9) -->
        <div
          v-if="sortedInstances.length > GRID_PAGE_SIZE"
          class="flex flex-col sm:flex-row items-center justify-between gap-3 p-3.5 bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-xl shadow-xs text-xs text-slate-500 dark:text-slate-400"
        >
          <div class="flex flex-wrap items-center gap-2">
            <span>
              Showing
              <strong class="text-slate-800 dark:text-slate-200">{{ (gridPage - 1) * GRID_PAGE_SIZE + 1 }}</strong>
              to
              <strong class="text-slate-800 dark:text-slate-200">{{
                Math.min(gridPage * GRID_PAGE_SIZE, sortedInstances.length)
              }}</strong>
              of
              <strong class="text-slate-800 dark:text-slate-200">{{ sortedInstances.length }}</strong>
              instances
            </span>

            <span
              v-if="inventoryStatusSummary.criticalCount > 0"
              class="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-rose-100 dark:bg-rose-950/60 text-rose-700 dark:text-rose-300"
            >
              {{ inventoryStatusSummary.criticalCount }} Critical
            </span>
            <span
              v-if="inventoryStatusSummary.warningCount > 0"
              class="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-amber-100 dark:bg-amber-950/60 text-amber-700 dark:text-amber-300"
            >
              {{ inventoryStatusSummary.warningCount }} Warning
            </span>
          </div>

          <!-- Pagination Controls -->
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              @click="gridPage--"
              :disabled="gridPage <= 1"
              class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-[#1f283d] bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-slate-50 dark:hover:bg-[#1f283d] transition cursor-pointer flex items-center gap-1 text-xs font-medium"
            >
              <ChevronLeft class="w-3.5 h-3.5 text-slate-400" />
              <span>Prev</span>
            </button>

            <div class="flex items-center gap-1">
              <template v-for="(p, idx) in getVisiblePages(gridPage, gridTotalPages)" :key="idx">
                <span v-if="p < 0" class="px-1 text-slate-400 select-none">...</span>
                <button
                  v-else
                  type="button"
                  @click="gridPage = p"
                  :class="[
                    gridPage === p
                      ? 'bg-blue-600 text-white font-bold border-blue-600 shadow-xs'
                      : 'bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 border border-slate-200 dark:border-[#1f283d] hover:bg-slate-50 dark:hover:bg-[#1f283d]',
                    'min-w-7 h-7 px-2 rounded-lg text-xs flex items-center justify-center transition cursor-pointer font-medium',
                  ]"
                >
                  {{ p }}
                </button>
              </template>
            </div>

            <button
              type="button"
              @click="gridPage++"
              :disabled="gridPage >= gridTotalPages"
              class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-[#1f283d] bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-slate-50 dark:hover:bg-[#1f283d] transition cursor-pointer flex items-center gap-1 text-xs font-medium"
            >
              <span>Next</span>
              <ChevronRight class="w-3.5 h-3.5 text-slate-400" />
            </button>
          </div>
        </div>
      </div>

      <!-- ===================================================================== -->
      <div v-else class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-xl shadow-sm">
        <div
          class="overflow-x-auto min-h-[340px]"
          role="region"
          aria-label="Server metrics table, scroll horizontally for more metrics"
          tabindex="0"
        >
          <table class="w-full text-left text-xs text-slate-700 dark:text-slate-300">
            <thead
              class="bg-slate-50/80 dark:bg-[#0e1422] border-b border-slate-200 dark:border-[#1f283d] text-[11px] font-semibold text-slate-500 dark:text-slate-400 whitespace-nowrap"
            >
              <tr>
                <th class="py-3 px-2.5 2xl:px-3.5 min-w-[160px]">
                  <div class="flex items-center gap-1.5">
                    <button
                      @click="toggleExpandAll"
                      class="p-0.5 rounded text-slate-400 hover:text-slate-700 dark:hover:text-white transition cursor-pointer"
                      :title="isAllExpanded ? 'Collapse all rows' : 'Expand all rows'"
                    >
                      <ChevronRight
                        class="w-3.5 h-3.5 transition-transform duration-200"
                        :class="{ 'rotate-90': isAllExpanded }"
                      />
                    </button>
                    <span>System Name</span>
                  </div>
                </th>
                <th class="py-3 px-2.5 2xl:px-3.5 min-w-[95px]">Type Instances</th>
                <th class="py-3 px-2.5 2xl:px-3.5 min-w-[95px]">Group / Tags</th>
                <th class="py-3 px-2.5 2xl:px-3.5 min-w-[95px]">Hostname</th>
                <th class="py-3 px-2.5 2xl:px-3.5 min-w-[95px]">IP Address</th>
                <th class="py-3 px-2.5 2xl:px-3.5 min-w-[105px]">CPU</th>
                <th class="py-3 px-2.5 2xl:px-3.5 min-w-[115px]">Memory</th>
                <th class="py-3 px-2.5 2xl:px-3.5 min-w-[95px]">Disk</th>
                <th class="py-3 px-2.5 2xl:px-3.5 min-w-[105px]">RX</th>
                <th class="py-3 px-2.5 2xl:px-3.5 min-w-[105px]">TX</th>
                <th class="py-3 px-2.5 2xl:px-3.5 text-right min-w-[65px]">Actions</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 dark:divide-[#1a2236]">
              <template v-for="(inst, index) in paginatedTableInstances" :key="inst.id">
                <tr
                  class="hover:bg-slate-50/60 dark:hover:bg-[#141b2c] transition"
                  :class="[
                    expandedRows[inst.id] ? 'bg-slate-50/50 dark:bg-[#131929]' : '',
                    getInstanceStatus(inst).severity === 'critical' ? 'bg-rose-50/20 dark:bg-rose-950/10' : '',
                    getInstanceStatus(inst).severity === 'warning' ? 'bg-amber-50/20 dark:bg-amber-950/10' : '',
                  ]"
                >
                  <!-- System Name Column -->
                  <td class="py-3 px-2.5 2xl:px-3.5 whitespace-nowrap">
                    <div class="flex items-center gap-1.5">
                      <button
                        @click="toggleRowExpand(inst.id)"
                        class="p-0.5 rounded text-slate-400 hover:text-slate-700 dark:hover:text-white transition cursor-pointer"
                        :title="expandedRows[inst.id] ? 'Collapse row details' : 'Expand row details'"
                      >
                        <ChevronRight
                          class="w-3.5 h-3.5 transition-transform duration-200"
                          :class="{ 'rotate-90': expandedRows[inst.id] }"
                        />
                      </button>
                      <span
                        class="w-2 h-2 rounded-full shrink-0"
                        :class="
                          inst.liveMetrics?.isOnline ? 'bg-emerald-500 shadow-xs shadow-emerald-500/50' : 'bg-slate-400'
                        "
                        :title="
                          inst.liveMetrics?.isOnline ? 'Online (Telemetry Active)' : 'Offline / Telemetry Inactive'
                        "
                      ></span>
                      <span
                        class="font-bold text-slate-900 dark:text-white cursor-pointer select-none"
                        @click="toggleRowExpand(inst.id)"
                      >
                        {{ inst.name }}
                      </span>

                      <!-- Telemetry Source Badge -->
                      <span
                        v-if="isSshInstance(inst)"
                        class="px-1.5 py-0.5 rounded text-[9px] font-semibold bg-sky-50 dark:bg-sky-950/60 text-sky-600 dark:text-sky-400 border border-sky-200 dark:border-sky-800/40 shrink-0"
                        title="Telemetry collected via SSH connection"
                      >
                        SSH
                      </span>
                      <span
                        v-else-if="inst.metricSource === 'zabbix'"
                        class="px-1.5 py-0.5 rounded text-[9px] font-semibold bg-violet-50 dark:bg-violet-950/60 text-violet-600 dark:text-violet-400 border border-violet-200 dark:border-violet-800/40 shrink-0"
                        title="Telemetry collected via Zabbix API"
                      >
                        Zabbix
                      </span>
                      <span
                        v-else
                        class="px-1.5 py-0.5 rounded text-[9px] font-semibold bg-emerald-50 dark:bg-emerald-950/60 text-emerald-600 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-800/40 shrink-0"
                        title="Telemetry collected via Prometheus"
                      >
                        Prometheus
                      </span>

                      <!-- Semantic Priority Badge -->
                      <span
                        v-if="getInstanceStatus(inst).severity === 'critical'"
                        class="px-1.5 py-0.5 rounded text-[9px] font-bold bg-rose-100 dark:bg-rose-950/80 text-rose-700 dark:text-rose-300 border border-rose-300/50 dark:border-rose-800/50 shrink-0"
                        :title="`Critical threshold exceeded on ${getInstanceStatus(inst).criticalResource?.toUpperCase()}${getInstanceStatus(inst).criticalMount ? ` [${getInstanceStatus(inst).criticalMount}]` : ''} (${getInstanceStatus(inst).maxUsage.toFixed(1)}%)`"
                      >
                        CRITICAL
                      </span>
                      <span
                        v-else-if="getInstanceStatus(inst).severity === 'warning'"
                        class="px-1.5 py-0.5 rounded text-[9px] font-bold bg-amber-100 dark:bg-amber-950/80 text-amber-700 dark:text-amber-300 border border-amber-300/50 dark:border-amber-800/50 shrink-0"
                        :title="`Warning threshold exceeded on ${getInstanceStatus(inst).criticalResource?.toUpperCase()}${getInstanceStatus(inst).criticalMount ? ` [${getInstanceStatus(inst).criticalMount}]` : ''} (${getInstanceStatus(inst).maxUsage.toFixed(1)}%)`"
                      >
                        WARNING
                      </span>
                    </div>
                  </td>

                  <!-- Type Column -->
                  <td class="py-3 px-2.5 2xl:px-3.5 whitespace-nowrap">
                    <span
                      class="px-2 py-0.5 rounded text-[10px] font-medium bg-indigo-50 dark:bg-indigo-950/50 text-indigo-600 dark:text-indigo-300 border border-indigo-200 dark:border-indigo-800/50"
                    >
                      {{ instanceTypeLabel(inst.instanceType) }}
                    </span>
                  </td>

                  <!-- Group / Tags Column -->
                  <td class="py-3 px-2.5 2xl:px-3.5 whitespace-nowrap">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span
                        v-if="inst.groupName"
                        class="px-2 py-0.5 rounded text-[10px] font-medium bg-slate-100 dark:bg-[#192236] text-slate-600 dark:text-slate-300 border border-slate-200 dark:border-[#222c42]"
                      >
                        {{ inst.groupName }}
                      </span>
                      <span
                        v-for="t in inst.tags || []"
                        :key="t"
                        class="px-1.5 py-0.5 rounded text-[9px] font-normal bg-blue-500/10 text-blue-600 dark:text-blue-400 border border-blue-500/20"
                      >
                        {{ t }}
                      </span>
                      <span
                        v-if="!inst.groupName && (!inst.tags || inst.tags.length === 0)"
                        class="text-xs text-slate-400 font-mono"
                      >
                        N/A
                      </span>
                    </div>
                  </td>

                  <!-- Hostname Column -->
                  <td class="py-3 px-2.5 2xl:px-3.5 whitespace-nowrap">
                    <span
                      class="font-mono text-xs font-semibold text-slate-700 dark:text-slate-200"
                      :title="inst.liveMetrics?.detectedHostname || inst.hostname || inst.host"
                    >
                      {{
                        inst.liveMetrics?.detectedHostname ||
                        inst.hostname ||
                        (inst.host !== inst.ipAddress ? inst.host : 'N/A')
                      }}
                    </span>
                  </td>

                  <!-- IP Address Column -->
                  <td class="py-3 px-2.5 2xl:px-3.5 whitespace-nowrap">
                    <span class="font-mono text-xs text-slate-600 dark:text-slate-300">
                      {{ inst.ipAddress || inst.host }}
                    </span>
                  </td>

                  <!-- CPU Column -->
                  <td class="py-3 px-2.5 2xl:px-3.5 whitespace-nowrap">
                    <div class="flex items-center gap-1.5">
                      <span class="w-9 font-semibold">
                        {{
                          inst.liveMetrics?.cpuPct !== null && inst.liveMetrics?.cpuPct !== undefined
                            ? `${inst.liveMetrics.cpuPct}%`
                            : 'N/A'
                        }}
                      </span>
                      <div class="w-14 bg-slate-100 dark:bg-[#1a2133] h-1.5 rounded-full overflow-hidden">
                        <div
                          class="h-full rounded-full transition-all duration-500"
                          :class="getBarColor(inst.liveMetrics?.cpuPct)"
                          :style="{ width: `${Math.min(100, Math.max(0, inst.liveMetrics?.cpuPct || 0))}%` }"
                        ></div>
                      </div>
                      <span
                        v-if="inst.liveMetrics?.cpuCount"
                        class="text-[10px] text-slate-400 dark:text-slate-500 font-mono"
                        title="Logical vCPU Cores"
                      >
                        {{ inst.liveMetrics.cpuCount }}c
                      </span>
                    </div>
                  </td>

                  <!-- Memory Column -->
                  <td class="py-3 px-2.5 2xl:px-3.5 whitespace-nowrap">
                    <div class="flex items-center gap-1.5">
                      <span class="w-9 font-semibold">
                        {{
                          inst.liveMetrics?.memPct !== null && inst.liveMetrics?.memPct !== undefined
                            ? `${inst.liveMetrics.memPct}%`
                            : 'N/A'
                        }}
                      </span>
                      <div class="w-14 bg-slate-100 dark:bg-[#1a2133] h-1.5 rounded-full overflow-hidden">
                        <div
                          class="h-full rounded-full transition-all duration-500"
                          :class="getBarColor(inst.liveMetrics?.memPct)"
                          :style="{ width: `${Math.min(100, Math.max(0, inst.liveMetrics?.memPct || 0))}%` }"
                        ></div>
                      </div>
                    </div>
                    <div
                      v-if="inst.liveMetrics?.memTotalBytes"
                      class="text-[10px] text-slate-400 dark:text-slate-500 mt-0.5 font-mono"
                      :title="
                        usableSizeTitle(
                          inst.liveMetrics.memTotalBytes,
                          formatHardwareRam(inst.liveMetrics.memTotalBytes),
                        )
                      "
                    >
                      {{ (inst.liveMetrics.memUsedBytes / 1073741824).toFixed(1) }} /
                      {{ (inst.liveMetrics.memTotalBytes / 1073741824).toFixed(1) }} GB
                      <span v-if="formatHardwareRam(inst.liveMetrics.memTotalBytes)" class="text-slate-400/80"
                        >({{ formatHardwareRam(inst.liveMetrics.memTotalBytes) }})</span
                      >
                    </div>
                  </td>

                  <!-- Disk Column (Overall Storage) -->
                  <td class="py-3 px-2.5 2xl:px-3.5 whitespace-nowrap">
                    <div class="flex items-center gap-1.5">
                      <span class="w-9 font-semibold">
                        {{ getOverallDisk(inst).pct !== null ? `${getOverallDisk(inst).pct}%` : 'N/A' }}
                      </span>
                      <div class="w-14 bg-slate-100 dark:bg-[#1a2133] h-1.5 rounded-full overflow-hidden">
                        <div
                          class="h-full rounded-full transition-all duration-500"
                          :class="getBarColor(getOverallDisk(inst).pct)"
                          :style="{ width: `${Math.min(100, Math.max(0, getOverallDisk(inst).pct || 0))}%` }"
                        ></div>
                      </div>
                    </div>
                    <div
                      v-if="getOverallDisk(inst).totalBytes > 0"
                      class="text-[10px] text-slate-400 dark:text-slate-500 mt-0.5 font-mono"
                      :title="
                        usableSizeTitle(
                          getOverallDisk(inst).totalBytes,
                          formatHardwareDisk(getOverallDisk(inst).totalBytes),
                        )
                      "
                    >
                      {{ (getOverallDisk(inst).usedBytes / 1073741824).toFixed(1) }} /
                      {{ (getOverallDisk(inst).totalBytes / 1073741824).toFixed(1) }} GB
                      <span v-if="formatHardwareDisk(getOverallDisk(inst).totalBytes)" class="text-slate-400/80"
                        >({{ formatHardwareDisk(getOverallDisk(inst).totalBytes) }})</span
                      >
                    </div>
                  </td>

                  <!-- RX Column -->
                  <td class="py-3 px-2.5 2xl:px-3.5 font-semibold whitespace-nowrap">
                    <div class="flex items-center gap-1 font-mono text-slate-800 dark:text-slate-200">
                      <ArrowDown class="w-3 h-3 text-slate-400 shrink-0" />
                      <span>{{ formatRateMB(inst.liveMetrics?.netDownloadMb) }}</span>
                    </div>
                  </td>

                  <!-- TX Column -->
                  <td class="py-3 px-2.5 2xl:px-3.5 font-semibold whitespace-nowrap">
                    <div class="flex items-center gap-1 font-mono text-slate-800 dark:text-slate-200">
                      <ArrowUp class="w-3 h-3 text-slate-400 shrink-0" />
                      <span>{{ formatRateMB(inst.liveMetrics?.netUploadMb) }}</span>
                    </div>
                  </td>

                  <!-- Actions Column -->
                  <td class="py-3 px-2.5 2xl:px-3.5 text-right whitespace-nowrap">
                    <div class="flex items-center justify-end gap-1 dropdown-container">
                      <button
                        @click="toggleAlert(inst)"
                        class="p-1 rounded hover:bg-slate-100 dark:hover:bg-[#1a2337] cursor-pointer"
                        :title="inst.alertEnabled ? 'Alerts active' : 'Alerts muted'"
                      >
                        <Bell
                          v-if="inst.alertEnabled"
                          class="w-3.5 h-3.5 text-slate-500 dark:text-slate-400 hover:text-slate-800 dark:hover:text-white"
                        />
                        <BellOff v-else class="w-3.5 h-3.5 text-slate-400 dark:text-slate-600" />
                      </button>

                      <div class="relative" :class="{ 'z-40': activeDropdownId === inst.id }">
                        <button
                          @click="activeDropdownId = activeDropdownId === inst.id ? null : inst.id"
                          class="p-1 rounded hover:bg-slate-100 dark:hover:bg-[#1a2337] cursor-pointer"
                        >
                          <MoreHorizontal class="w-4 h-4 text-slate-400 hover:text-slate-700 dark:hover:text-white" />
                        </button>

                        <div
                          v-if="activeDropdownId === inst.id"
                          class="absolute right-0 z-50 w-44 bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#222c42] rounded-xl shadow-2xl py-1 text-xs text-left animate-in fade-in"
                          :class="
                            paginatedTableInstances.length >= 4 &&
                            index >= Math.floor(paginatedTableInstances.length / 2)
                              ? 'bottom-full mb-1.5'
                              : 'top-6'
                          "
                        >
                          <button
                            @click="openHistoryModal(inst)"
                            class="w-full flex items-center gap-2 px-3 py-1.5 hover:bg-slate-100 dark:hover:bg-[#1f283d] cursor-pointer"
                          >
                            <History class="w-3.5 h-3.5 text-slate-400" />
                            <span>View History</span>
                          </button>
                          <!-- Fetch via SSH (if linked to Remote Host) -->
                          <button
                            v-if="inst.remoteHostId"
                            @click="fetchSSHMetrics(inst)"
                            :disabled="fetchingSshId === inst.id"
                            class="w-full flex items-center gap-2 px-3 py-1.5 hover:bg-slate-100 dark:hover:bg-[#1f283d] cursor-pointer disabled:opacity-50"
                          >
                            <RefreshCw
                              class="w-3.5 h-3.5 text-slate-400"
                              :class="{ 'animate-spin': fetchingSshId === inst.id }"
                            />
                            <span>{{ fetchingSshId === inst.id ? 'Fetching SSH...' : 'Fetch via SSH' }}</span>
                          </button>
                          <button
                            v-if="
                              inst.isOwner ||
                              inst.userPermission === 'manage' ||
                              authStore.user?.role?.toUpperCase() === 'ADMIN'
                            "
                            @click="openShareModal(inst)"
                            class="w-full flex items-center gap-2 px-3 py-1.5 hover:bg-slate-100 dark:hover:bg-[#1f283d] cursor-pointer"
                          >
                            <Share2 class="w-3.5 h-3.5 text-slate-400" />
                            <span>Manage Shares ({{ inst.sharesCount }})</span>
                          </button>
                          <button
                            v-if="
                              inst.isOwner ||
                              inst.userPermission === 'manage' ||
                              authStore.user?.role?.toUpperCase() === 'ADMIN'
                            "
                            @click="openEditModal(inst)"
                            class="w-full flex items-center gap-2 px-3 py-1.5 hover:bg-slate-100 dark:hover:bg-[#1f283d] cursor-pointer"
                          >
                            <Edit2 class="w-3.5 h-3.5 text-slate-400" />
                            <span>Edit Instance</span>
                          </button>
                          <button
                            v-if="
                              inst.isOwner ||
                              inst.userPermission === 'manage' ||
                              authStore.user?.role?.toUpperCase() === 'ADMIN'
                            "
                            @click="confirmDelete(inst)"
                            class="w-full flex items-center gap-2 px-3 py-1.5 hover:bg-rose-50 dark:hover:bg-rose-950/30 text-rose-600 dark:text-rose-400 cursor-pointer"
                          >
                            <Trash2 class="w-3.5 h-3.5 text-rose-500" />
                            <span>Delete Instance</span>
                          </button>
                        </div>
                      </div>
                    </div>
                  </td>
                </tr>

                <!-- ============================================================= -->
                <!-- EXPANDED DETAIL SUB-ROW                                        -->
                <!-- ============================================================= -->
                <tr
                  v-if="expandedRows[inst.id]"
                  class="bg-slate-50/80 dark:bg-[#0c101b] border-y border-slate-200/80 dark:border-[#1e273d]"
                >
                  <td colspan="11" class="p-4 sm:p-5 space-y-4">
                    <!-- 1. Metadata Strip -->
                    <div
                      class="flex flex-wrap items-center justify-between gap-3 pb-3 border-b border-slate-200 dark:border-[#1b2336] text-xs"
                    >
                      <div class="flex flex-wrap items-center gap-2 sm:gap-3">
                        <!-- Hostname Badge -->
                        <div
                          class="flex items-center gap-1.5 bg-white dark:bg-[#141b2a] px-2.5 py-1 rounded-lg border border-slate-200 dark:border-[#222c42]"
                        >
                          <span class="text-slate-400 font-mono text-[11px]">Hostname:</span>
                          <span class="font-mono font-semibold text-slate-800 dark:text-slate-200">
                            {{ inst.liveMetrics?.detectedHostname || inst.hostname || inst.host }}
                          </span>
                        </div>

                        <!-- IP Address Badge -->
                        <div
                          class="flex items-center gap-1.5 bg-white dark:bg-[#141b2a] px-2.5 py-1 rounded-lg border border-slate-200 dark:border-[#222c42]"
                        >
                          <span class="text-slate-400 font-mono text-[11px]">IP:</span>
                          <span class="font-mono font-semibold text-slate-800 dark:text-slate-200">
                            {{ inst.ipAddress || inst.host }}
                          </span>
                        </div>

                        <!-- OS Version -->
                        <div
                          class="flex items-center gap-1.5 bg-white dark:bg-[#141b2a] px-2.5 py-1 rounded-lg border border-slate-200 dark:border-[#222c42]"
                        >
                          <span class="text-slate-400 font-mono text-[11px]">OS:</span>
                          <span class="font-semibold text-slate-800 dark:text-slate-200">
                            {{ inst.liveMetrics?.osVersion || 'Linux' }}
                          </span>
                        </div>

                        <!-- Uptime -->
                        <div
                          class="flex items-center gap-1.5 bg-white dark:bg-[#141b2a] px-2.5 py-1 rounded-lg border border-slate-200 dark:border-[#222c42]"
                        >
                          <span class="text-slate-400 font-mono text-[11px]">Uptime:</span>
                          <span class="font-semibold font-mono text-slate-800 dark:text-slate-200">
                            {{ inst.liveMetrics?.uptimeHuman || 'N/A' }}
                          </span>
                        </div>

                        <!-- Target Exporter Port / SSH Endpoint -->
                        <div
                          class="flex items-center gap-1.5 bg-white dark:bg-[#141b2a] px-2.5 py-1 rounded-lg border border-slate-200 dark:border-[#222c42]"
                        >
                          <span class="text-slate-400 font-mono text-[11px]">Target:</span>
                          <span class="font-mono text-slate-700 dark:text-slate-300">
                            {{
                              isSshInstance(inst)
                                ? `ssh://${inst.ipAddress || inst.host}:${inst.port || 22}`
                                : inst.metricSource === 'zabbix'
                                  ? `Zabbix API (${inst.ipAddress || inst.host})`
                                  : inst.prometheusTarget || `${inst.ipAddress || inst.host}:${inst.port || 8889}`
                            }}
                          </span>
                        </div>

                        <!-- Metric Source -->
                        <div
                          class="flex items-center gap-1.5 bg-white dark:bg-[#141b2a] px-2.5 py-1 rounded-lg border border-slate-200 dark:border-[#222c42]"
                        >
                          <span class="text-slate-400 font-mono text-[11px]">Source:</span>
                          <span class="font-semibold text-slate-800 dark:text-slate-200">
                            {{
                              inst.metricSource === 'zabbix'
                                ? 'Zabbix API'
                                : isSshInstance(inst)
                                  ? 'SSH Connections'
                                  : 'Prometheus'
                            }}
                          </span>
                        </div>

                        <!-- Owner -->
                        <div
                          class="flex items-center gap-1.5 bg-white dark:bg-[#141b2a] px-2.5 py-1 rounded-lg border border-slate-200 dark:border-[#222c42]"
                        >
                          <span class="text-slate-400 font-mono text-[11px]">Owner:</span>
                          <span class="font-semibold text-slate-800 dark:text-slate-200">
                            {{ inst.ownerUsername || 'Admin' }}
                          </span>
                        </div>

                        <!-- Visibility -->
                        <div
                          class="flex items-center gap-1.5 bg-white dark:bg-[#141b2a] px-2.5 py-1 rounded-lg border border-slate-200 dark:border-[#222c42]"
                        >
                          <span class="text-slate-400 font-mono text-[11px]">Visibility:</span>
                          <span
                            class="font-semibold"
                            :class="
                              inst.visibility === 'public' ? 'text-amber-500' : 'text-slate-600 dark:text-slate-400'
                            "
                          >
                            {{ inst.visibility === 'public' ? 'Public' : 'Private' }}
                          </span>
                        </div>
                      </div>

                      <div class="flex items-center gap-2">
                        <button
                          @click="openHistoryModal(inst)"
                          class="flex items-center gap-1 px-2.5 py-1 bg-white dark:bg-[#141b2a] hover:bg-slate-100 dark:hover:bg-[#1d273d] text-slate-700 dark:text-slate-200 border border-slate-200 dark:border-[#222c42] rounded-lg font-medium text-xs transition cursor-pointer"
                        >
                          <History class="w-3.5 h-3.5 text-slate-400" />
                          <span>View History</span>
                        </button>
                      </div>
                    </div>

                    <!-- 2. Metric Summary Cards (3 Columns) -->
                    <div class="grid grid-cols-1 md:grid-cols-3 gap-3.5">
                      <!-- Card 1: CPU & Load Averages -->
                      <div
                        class="bg-white dark:bg-[#111726] border border-slate-200 dark:border-[#1f293d] rounded-xl p-3.5 space-y-2.5 shadow-2xs"
                      >
                        <div class="flex items-center justify-between">
                          <div class="flex items-center gap-2 text-slate-700 dark:text-slate-200 font-bold text-xs">
                            <Cpu class="w-4 h-4 text-slate-400" />
                            <span>CPU & System Load</span>
                          </div>
                          <span
                            class="text-xs font-mono font-bold"
                            :class="
                              inst.liveMetrics?.cpuPct && inst.liveMetrics.cpuPct >= 80
                                ? 'text-rose-500'
                                : 'text-slate-800 dark:text-slate-200'
                            "
                          >
                            {{
                              inst.liveMetrics?.cpuPct !== null && inst.liveMetrics?.cpuPct !== undefined
                                ? `${inst.liveMetrics.cpuPct}%`
                                : 'N/A'
                            }}
                          </span>
                        </div>

                        <!-- CPU Progress Bar -->
                        <div class="w-full bg-slate-100 dark:bg-[#192236] h-2 rounded-full overflow-hidden">
                          <div
                            class="h-full rounded-full transition-all duration-500"
                            :class="getBarColor(inst.liveMetrics?.cpuPct)"
                            :style="{ width: `${Math.min(100, Math.max(0, inst.liveMetrics?.cpuPct || 0))}%` }"
                          ></div>
                        </div>

                        <div class="space-y-1.5 pt-1 text-xs">
                          <div class="flex justify-between items-center text-slate-500 dark:text-slate-400">
                            <span>CPU Cores:</span>
                            <span class="font-mono font-semibold text-slate-800 dark:text-slate-200">
                              {{ inst.liveMetrics?.cpuCount || 'N/A' }} Logical vCPU
                              <template
                                v-if="
                                  inst.liveMetrics?.cpuPhysicalCount &&
                                  inst.liveMetrics.cpuPhysicalCount !== inst.liveMetrics.cpuCount
                                "
                              >
                                ({{ inst.liveMetrics.cpuPhysicalCount }} Physical)
                              </template>
                            </span>
                          </div>

                          <div class="flex justify-between items-center text-slate-500 dark:text-slate-400">
                            <span>Load Avg (1m, 5m, 15m):</span>
                            <span class="font-mono font-semibold text-slate-800 dark:text-slate-200">
                              <template
                                v-if="inst.liveMetrics?.cpuLoad1m !== undefined && inst.liveMetrics?.cpuLoad1m !== null"
                              >
                                {{ inst.liveMetrics.cpuLoad1m }} / {{ inst.liveMetrics.cpuLoad5m ?? '-' }} /
                                {{ inst.liveMetrics.cpuLoad15m ?? '-' }}
                              </template>
                              <template v-else> N/A </template>
                            </span>
                          </div>
                        </div>
                      </div>

                      <!-- Card 2: Memory Breakdown (GB and %) -->
                      <div
                        class="bg-white dark:bg-[#111726] border border-slate-200 dark:border-[#1f293d] rounded-xl p-3.5 space-y-2.5 shadow-2xs"
                      >
                        <div class="flex items-center justify-between">
                          <div class="flex items-center gap-2 text-slate-700 dark:text-slate-200 font-bold text-xs">
                            <Layers class="w-4 h-4 text-slate-400" />
                            <span>Memory Breakdown</span>
                          </div>
                          <span
                            class="text-xs font-mono font-bold"
                            :class="
                              inst.liveMetrics?.memPct && inst.liveMetrics.memPct >= 85
                                ? 'text-rose-500'
                                : 'text-slate-800 dark:text-slate-200'
                            "
                          >
                            {{
                              inst.liveMetrics?.memPct !== null && inst.liveMetrics?.memPct !== undefined
                                ? `${inst.liveMetrics.memPct}%`
                                : 'N/A'
                            }}
                          </span>
                        </div>

                        <!-- Mem Progress Bar -->
                        <div class="w-full bg-slate-100 dark:bg-[#192236] h-2 rounded-full overflow-hidden">
                          <div
                            class="h-full rounded-full transition-all duration-500"
                            :class="getBarColor(inst.liveMetrics?.memPct)"
                            :style="{ width: `${Math.min(100, Math.max(0, inst.liveMetrics?.memPct || 0))}%` }"
                          ></div>
                        </div>

                        <div class="space-y-1.5 pt-1 text-xs">
                          <div class="flex justify-between items-center text-slate-500 dark:text-slate-400">
                            <span>Total Memory:</span>
                            <span class="font-mono font-semibold text-slate-800 dark:text-slate-200">
                              {{ formatBytesGB(inst.liveMetrics?.memTotalBytes) }} (100%)
                              <span
                                v-if="formatHardwareRam(inst.liveMetrics?.memTotalBytes)"
                                class="text-slate-400 font-normal text-[11px] ml-1"
                                >[{{ formatHardwareRam(inst.liveMetrics?.memTotalBytes) }} Spec]</span
                              >
                            </span>
                          </div>

                          <div class="flex justify-between items-center text-slate-500 dark:text-slate-400">
                            <span>Used Memory:</span>
                            <span class="font-mono font-semibold text-slate-800 dark:text-slate-200">
                              {{ formatBytesGB(inst.liveMetrics?.memUsedBytes) }} ({{
                                inst.liveMetrics?.memPct !== null && inst.liveMetrics?.memPct !== undefined
                                  ? `${inst.liveMetrics.memPct}%`
                                  : 'N/A'
                              }})
                            </span>
                          </div>

                          <div class="flex justify-between items-center text-slate-500 dark:text-slate-400">
                            <span>Free Memory:</span>
                            <span class="font-mono font-semibold text-slate-800 dark:text-slate-200">
                              {{ formatBytesGB(inst.liveMetrics?.memFreeBytes) }} ({{
                                getMemFreePct(inst.liveMetrics?.memPct)
                              }})
                            </span>
                          </div>
                        </div>
                      </div>

                      <!-- Card 3: Network Throughput -->
                      <div
                        class="bg-white dark:bg-[#111726] border border-slate-200 dark:border-[#1f293d] rounded-xl p-3.5 space-y-2.5 shadow-2xs"
                      >
                        <div class="flex items-center justify-between">
                          <div class="flex items-center gap-2 text-slate-700 dark:text-slate-200 font-bold text-xs">
                            <Network class="w-4 h-4 text-slate-400" />
                            <span>Network Activity</span>
                          </div>
                          <span class="text-xs font-mono font-bold text-slate-800 dark:text-slate-200">
                            {{
                              formatRateMB(
                                (inst.liveMetrics?.netDownloadMb || 0) + (inst.liveMetrics?.netUploadMb || 0),
                              )
                            }}
                          </span>
                        </div>

                        <div class="space-y-2 pt-1 text-xs">
                          <div
                            class="flex items-center justify-between p-2 rounded-lg bg-slate-50 dark:bg-[#141b2a] border border-slate-100 dark:border-[#1e273d]"
                          >
                            <div class="flex items-center gap-1.5 text-slate-600 dark:text-slate-300">
                              <ArrowDown class="w-3.5 h-3.5 text-slate-400" />
                              <span>RX:</span>
                            </div>
                            <div class="text-right">
                              <div class="font-mono font-semibold text-slate-900 dark:text-white">
                                {{ formatRateMB(inst.liveMetrics?.netDownloadMb) }}
                              </div>
                              <div class="text-[10px] font-mono text-slate-400">
                                {{ formatRateBits(inst.liveMetrics?.netDownloadMb) }}
                              </div>
                            </div>
                          </div>

                          <div
                            class="flex items-center justify-between p-2 rounded-lg bg-slate-50 dark:bg-[#141b2a] border border-slate-100 dark:border-[#1e273d]"
                          >
                            <div class="flex items-center gap-1.5 text-slate-600 dark:text-slate-300">
                              <ArrowUp class="w-3.5 h-3.5 text-slate-400" />
                              <span>TX:</span>
                            </div>
                            <div class="text-right">
                              <div class="font-mono font-semibold text-slate-900 dark:text-white">
                                {{ formatRateMB(inst.liveMetrics?.netUploadMb) }}
                              </div>
                              <div class="text-[10px] font-mono text-slate-400">
                                {{ formatRateBits(inst.liveMetrics?.netUploadMb) }}
                              </div>
                            </div>
                          </div>
                        </div>
                      </div>
                    </div>

                    <!-- 3. All Disk Mountpoints Table -->
                    <div
                      class="bg-white dark:bg-[#111726] border border-slate-200 dark:border-[#1f293d] rounded-xl overflow-hidden shadow-2xs"
                    >
                      <div
                        class="flex items-center justify-between px-4 py-2.5 bg-slate-50/80 dark:bg-[#0e1422] border-b border-slate-200 dark:border-[#1f283d]"
                      >
                        <div class="flex items-center gap-2 font-bold text-xs text-slate-800 dark:text-slate-200">
                          <HardDrive class="w-4 h-4 text-slate-400" />
                          <span>All Mounted Disks & Partitions ({{ inst.liveMetrics?.disks?.length || 0 }})</span>
                        </div>
                        <span class="text-[11px] text-slate-400 font-mono"> Root & Storage Mountpoints </span>
                      </div>

                      <div class="overflow-x-auto">
                        <table class="w-full text-left text-xs">
                          <thead
                            class="bg-slate-50/40 dark:bg-[#131928] text-[11px] font-semibold text-slate-500 dark:text-slate-400 border-b border-slate-100 dark:border-[#1a2336]"
                          >
                            <tr>
                              <th class="py-2.5 px-3.5">Mountpoint</th>
                              <th class="py-2.5 px-3.5">Device</th>
                              <th class="py-2.5 px-3.5">Filesystem</th>
                              <th class="py-2.5 px-3.5">Total</th>
                              <th class="py-2.5 px-3.5">Used</th>
                              <th class="py-2.5 px-3.5">Free</th>
                              <th class="py-2.5 px-3.5 min-w-[130px]">Usage (%)</th>
                            </tr>
                          </thead>
                          <tbody class="divide-y divide-slate-100 dark:divide-[#182133]">
                            <tr
                              v-for="d in (inst.liveMetrics?.disks || []).filter(
                                (d) => !isIgnoredMount(d.mountpoint, d.device, d.fsType),
                              )"
                              :key="d.mountpoint"
                              class="hover:bg-slate-50/50 dark:hover:bg-[#141c2e] transition"
                            >
                              <td class="py-2 px-3.5 font-mono font-bold text-slate-900 dark:text-white">
                                {{ d.mountpoint }}
                              </td>
                              <td class="py-2 px-3.5 font-mono text-slate-600 dark:text-slate-300">
                                {{ d.device || 'N/A' }}
                              </td>
                              <td class="py-2 px-3.5 font-mono text-slate-600 dark:text-slate-300">
                                <span
                                  class="px-1.5 py-0.5 rounded text-[10px] bg-slate-100 dark:bg-[#192236] border border-slate-200 dark:border-[#222c42]"
                                >
                                  {{ d.fsType || 'auto' }}
                                </span>
                              </td>
                              <td class="py-2 px-3.5 font-mono text-slate-700 dark:text-slate-300">
                                {{ formatBytesGB(d.totalBytes) }}
                              </td>
                              <td class="py-2 px-3.5 font-mono font-semibold text-slate-800 dark:text-slate-200">
                                {{ formatBytesGB(d.usedBytes) }}
                              </td>
                              <td class="py-2 px-3.5 font-mono text-slate-700 dark:text-slate-300">
                                {{ formatBytesGB(d.freeBytes) }}
                              </td>
                              <td class="py-2 px-3.5 whitespace-nowrap">
                                <div class="flex items-center gap-2">
                                  <span class="w-10 font-mono font-semibold text-slate-800 dark:text-slate-200">
                                    {{ d.usagePct }}%
                                  </span>
                                  <div class="w-20 bg-slate-100 dark:bg-[#1a2133] h-2 rounded-full overflow-hidden">
                                    <div
                                      class="h-full rounded-full transition-all duration-500"
                                      :class="getBarColor(d.usagePct)"
                                      :style="{ width: `${Math.min(100, Math.max(0, d.usagePct || 0))}%` }"
                                    ></div>
                                  </div>
                                </div>
                              </td>
                            </tr>
                            <tr
                              v-if="
                                !inst.liveMetrics?.disks ||
                                (inst.liveMetrics.disks || []).filter(
                                  (d) => !isIgnoredMount(d.mountpoint, d.device, d.fsType),
                                ).length === 0
                              "
                            >
                              <td colspan="7" class="py-4 text-center text-xs text-slate-400 font-sans">
                                No mounted filesystem metrics available for this instance.
                              </td>
                            </tr>
                          </tbody>
                        </table>
                      </div>
                    </div>
                  </td>
                </tr>
              </template>

              <!-- Empty State -->
              <tr v-if="filteredInstances.length === 0">
                <td colspan="11" class="py-12 text-center text-slate-400 dark:text-slate-500">
                  <Server class="w-8 h-8 mx-auto mb-2 opacity-30" />
                  <p class="font-semibold text-xs text-slate-600 dark:text-slate-300">No monitoring instances found</p>
                  <p class="text-[11px] text-slate-400 mt-0.5">Try adjusting your search or group filter.</p>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Table View Pagination Bar (Only when instances exceed 12) -->
        <div
          v-if="sortedInstances.length > TABLE_PAGE_SIZE"
          class="flex flex-col sm:flex-row items-center justify-between gap-3 px-4 py-3 border-t border-slate-200 dark:border-[#1f283d] bg-slate-50/50 dark:bg-[#0c101b] rounded-b-xl text-xs text-slate-500 dark:text-slate-400"
        >
          <div class="flex flex-wrap items-center gap-2">
            <span>
              Showing
              <strong class="text-slate-800 dark:text-slate-200">{{ (tablePage - 1) * TABLE_PAGE_SIZE + 1 }}</strong>
              to
              <strong class="text-slate-800 dark:text-slate-200">{{
                Math.min(tablePage * TABLE_PAGE_SIZE, sortedInstances.length)
              }}</strong>
              of
              <strong class="text-slate-800 dark:text-slate-200">{{ sortedInstances.length }}</strong>
              instances
            </span>

            <span
              v-if="inventoryStatusSummary.criticalCount > 0"
              class="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-rose-100 dark:bg-rose-950/60 text-rose-700 dark:text-rose-300"
            >
              {{ inventoryStatusSummary.criticalCount }} Critical
            </span>
            <span
              v-if="inventoryStatusSummary.warningCount > 0"
              class="px-2 py-0.5 rounded-full text-[10px] font-semibold bg-amber-100 dark:bg-amber-950/60 text-amber-700 dark:text-amber-300"
            >
              {{ inventoryStatusSummary.warningCount }} Warning
            </span>
          </div>

          <!-- Pagination Controls -->
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              @click="tablePage--"
              :disabled="tablePage <= 1"
              class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-[#1f283d] bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-slate-50 dark:hover:bg-[#1f283d] transition cursor-pointer flex items-center gap-1 text-xs font-medium"
            >
              <ChevronLeft class="w-3.5 h-3.5 text-slate-400" />
              <span>Prev</span>
            </button>

            <div class="flex items-center gap-1">
              <template v-for="(p, idx) in getVisiblePages(tablePage, tableTotalPages)" :key="idx">
                <span v-if="p < 0" class="px-1 text-slate-400 select-none">...</span>
                <button
                  v-else
                  type="button"
                  @click="tablePage = p"
                  :class="[
                    tablePage === p
                      ? 'bg-blue-600 text-white font-bold border-blue-600 shadow-xs'
                      : 'bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 border border-slate-200 dark:border-[#1f283d] hover:bg-slate-50 dark:hover:bg-[#1f283d]',
                    'min-w-7 h-7 px-2 rounded-lg text-xs flex items-center justify-center transition cursor-pointer font-medium',
                  ]"
                >
                  {{ p }}
                </button>
              </template>
            </div>

            <button
              type="button"
              @click="tablePage++"
              :disabled="tablePage >= tableTotalPages"
              class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-[#1f283d] bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-slate-50 dark:hover:bg-[#1f283d] transition cursor-pointer flex items-center gap-1 text-xs font-medium"
            >
              <span>Next</span>
              <ChevronRight class="w-3.5 h-3.5 text-slate-400" />
            </button>
          </div>
        </div>
      </div>
    </div>
    <!-- Close Tab 1: Server Monitoring -->

    <!-- ===================================================================== -->
    <!-- TAB 2: CONTAINER DOCKER MONITORING                                   -->
    <!-- ===================================================================== -->
    <div v-if="activeTab === 'containers'" class="space-y-6 mt-6 animate-in fade-in duration-150">
      <!-- Container Toolbar: Queue engine status, Instant Search, Host Filter, Sort, View Switcher -->
      <div
        class="flex flex-col 2xl:flex-row items-stretch 2xl:items-center justify-between gap-3 bg-slate-50/80 dark:bg-[#0d121f] p-3 rounded-xl border border-slate-200/80 dark:border-[#1b2234]"
      >
        <div class="flex flex-wrap items-center gap-2 text-xs text-slate-500 dark:text-slate-400 font-medium">
          <div class="flex items-center gap-1.5">
            <span class="w-2 h-2 rounded-full bg-emerald-500 animate-pulse"></span>
            <span
              >Queue Engine:
              <strong>{{
                autoRefreshInterval === 0
                  ? 'Paused'
                  : autoRefreshInterval < 60
                    ? `${autoRefreshInterval}s`
                    : `${autoRefreshInterval / 60}m`
              }}</strong></span
            >
          </div>
          <span class="text-slate-300 dark:text-slate-600">•</span>
          <span
            >Containers: <strong>{{ dockerContainers.length }}</strong></span
          >
          <span class="text-slate-300 dark:text-slate-600">•</span>
          <span
            >Active Nodes: <strong>{{ containerStats.hostsCount }}</strong></span
          >
          <template v-if="lastPolledHuman">
            <span class="text-slate-300 dark:text-slate-600">•</span>
            <span
              >Last polled: <strong>{{ lastPolledHuman }}</strong></span
            >
          </template>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <!-- Container Search -->
          <div class="relative min-w-0 w-full sm:w-56">
            <Search class="w-3.5 h-3.5 text-slate-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
            <input
              v-model="containerSearch"
              type="text"
              placeholder="Search container, image, host..."
              class="w-full pl-8 pr-3 py-1.5 text-xs bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-800 dark:text-slate-200 placeholder-slate-400 focus:outline-none focus:border-blue-500 transition"
            />
          </div>

          <!-- Host Node Filter -->
          <select
            v-model="containerHostFilter"
            class="px-2.5 py-1.5 text-xs bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-700 dark:text-slate-300 focus:outline-none focus:border-blue-500 transition cursor-pointer"
          >
            <option value="ALL">All Nodes ({{ dockerContainers.length }})</option>
            <option v-for="h in containerHosts" :key="h" :value="h">
              Node: {{ h }} ({{ dockerContainers.filter((c) => c.hostname === h).length }})
            </option>
          </select>

          <!-- Sort Selector -->
          <select
            v-model="containerSortBy"
            class="px-2.5 py-1.5 text-xs bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-700 dark:text-slate-300 focus:outline-none focus:border-blue-500 transition cursor-pointer"
          >
            <option value="usage">Sort: Highest Usage (CPU / RAM)</option>
            <option value="cpu">Sort: CPU Usage</option>
            <option value="mem">Sort: Memory Usage</option>
            <option value="name">Sort: Container Name</option>
            <option value="host">Sort: Host Node</option>
          </select>

          <!-- Sort Direction Toggle -->
          <button
            @click="containerSortDir = containerSortDir === 'desc' ? 'asc' : 'desc'"
            class="p-1.5 bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] text-slate-700 dark:text-slate-300 rounded-lg hover:bg-slate-50 dark:hover:bg-[#161c2d] transition cursor-pointer"
            :title="containerSortDir === 'desc' ? 'Descending' : 'Ascending'"
          >
            <ArrowDown v-if="containerSortDir === 'desc'" class="w-3.5 h-3.5 text-slate-500 dark:text-slate-400" />
            <ArrowUp v-else class="w-3.5 h-3.5 text-slate-500 dark:text-slate-400" />
          </button>

          <!-- View Mode Switcher -->
          <div
            class="flex items-center bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-lg p-0.5"
          >
            <button
              @click="containerViewMode = 'grid'"
              :class="
                containerViewMode === 'grid'
                  ? 'bg-slate-100 dark:bg-[#1e273c] text-blue-600 dark:text-blue-400 shadow-xs'
                  : 'text-slate-400 hover:text-slate-600 dark:hover:text-slate-200'
              "
              class="p-1 rounded-md transition cursor-pointer"
              title="Grid Card View"
            >
              <LayoutGrid class="w-3.5 h-3.5" />
            </button>
            <button
              @click="containerViewMode = 'table'"
              :class="
                containerViewMode === 'table'
                  ? 'bg-slate-100 dark:bg-[#1e273c] text-blue-600 dark:text-blue-400 shadow-xs'
                  : 'text-slate-400 hover:text-slate-600 dark:hover:text-slate-200'
              "
              class="p-1 rounded-md transition cursor-pointer"
              title="Table Details View"
            >
              <List class="w-3.5 h-3.5" />
            </button>
          </div>
        </div>
      </div>

      <!-- Loading State -->
      <div
        v-if="loadingContainers"
        class="p-12 text-center bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1b2234] rounded-2xl"
      >
        <RefreshCw class="w-6 h-6 animate-spin mx-auto text-blue-500" />
        <p class="text-xs text-slate-400 mt-2 font-medium">Fetching Docker container metrics from Prometheus...</p>
      </div>

      <!-- Empty State -->
      <div
        v-else-if="filteredContainers.length === 0"
        class="p-12 text-center bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1b2234] rounded-2xl space-y-2"
      >
        <Layers class="w-8 h-8 mx-auto text-slate-400" />
        <div class="text-sm font-bold text-slate-900 dark:text-white">No Docker Containers Found</div>
        <p class="text-xs text-slate-500 dark:text-slate-400 max-w-sm mx-auto">
          No active Docker containers match the filter criteria or telemetry has not reported yet from OpenTelemetry
          collector.
        </p>
      </div>

      <!-- Container Grid View (Cards) -->
      <div v-else-if="containerViewMode === 'grid'" class="space-y-4">
        <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-5" style="gap: 1.25rem">
          <div
            v-for="c in paginatedGridContainers"
            :key="c.id"
            class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-xl p-5 space-y-4 shadow-sm hover:border-slate-300 dark:hover:border-[#2a3652] transition flex flex-col justify-between"
            style="padding: 1.25rem"
          >
            <!-- Card Header -->
            <div class="space-y-2 pb-3 border-b border-slate-100 dark:border-[#161c2d]">
              <div class="flex items-start justify-between gap-2">
                <div class="flex items-center gap-2 min-w-0">
                  <span class="w-2.5 h-2.5 rounded-full bg-emerald-500 shrink-0 shadow-sm shadow-emerald-500/50"></span>
                  <div class="min-w-0">
                    <h3 class="text-sm font-bold text-slate-900 dark:text-white truncate" :title="c.containerName">
                      {{ c.containerName }}
                    </h3>
                  </div>
                </div>
                <span
                  class="px-2 py-0.5 rounded text-[10px] font-semibold bg-slate-100 dark:bg-[#182032] text-slate-600 dark:text-slate-300 border border-slate-200 dark:border-[#1f283d] shrink-0 font-mono"
                >
                  {{ c.hostname }}
                </span>
              </div>

              <!-- Image name badge -->
              <div class="flex items-center gap-1.5 text-[11px] font-mono text-slate-500 dark:text-slate-400 truncate">
                <span
                  class="px-2.5 py-1 rounded-lg bg-slate-50 dark:bg-[#0c101a] border border-slate-200/60 dark:border-[#1b2234] truncate max-w-full text-slate-600 dark:text-slate-400"
                >
                  {{ c.imageName }}
                </span>
              </div>
            </div>

            <!-- Resource Gauges (CPU & Memory) -->
            <div class="space-y-3.5">
              <!-- CPU Usage -->
              <div class="space-y-1.5">
                <div class="flex items-center justify-between text-xs">
                  <span class="text-slate-500 dark:text-slate-400 font-medium flex items-center gap-1.5">
                    <Cpu class="w-3.5 h-3.5 text-slate-400" />
                    <span>CPU Usage</span>
                  </span>
                  <span class="font-bold text-slate-900 dark:text-white font-mono">
                    {{ c.cpuPct != null ? `${c.cpuPct.toFixed(1)}%` : '0%' }}
                  </span>
                </div>
                <div class="h-2 w-full bg-slate-100 dark:bg-slate-800 rounded-full overflow-hidden">
                  <div
                    class="h-full rounded-full transition-all duration-300"
                    :class="getBarColor(c.cpuPct)"
                    :style="{ width: `${Math.min(100, Math.max(0, c.cpuPct ?? 0))}%` }"
                  ></div>
                </div>
              </div>

              <!-- Memory Usage -->
              <div class="space-y-1.5">
                <div class="flex items-center justify-between text-xs">
                  <span class="text-slate-500 dark:text-slate-400 font-medium flex items-center gap-1.5">
                    <HardDrive class="w-3.5 h-3.5 text-slate-400" />
                    <span>Memory</span>
                  </span>
                  <span class="font-bold text-slate-900 dark:text-white font-mono">
                    {{ c.memPct != null ? `${c.memPct.toFixed(1)}%` : '0%' }}
                  </span>
                </div>
                <div class="h-2 w-full bg-slate-100 dark:bg-slate-800 rounded-full overflow-hidden">
                  <div
                    class="h-full rounded-full transition-all duration-300"
                    :class="getBarColor(c.memPct)"
                    :style="{ width: `${Math.min(100, Math.max(0, c.memPct ?? 0))}%` }"
                  ></div>
                </div>
                <div class="flex items-center justify-between text-[11px] text-slate-400 pt-0.5">
                  <span>{{ formatBytesHuman(c.memUsageBytes) }} / {{ formatBytesHuman(c.memLimitBytes) }}</span>
                  <span v-if="c.memCacheBytes > 0">{{ formatBytesHuman(c.memCacheBytes) }} cache</span>
                </div>
              </div>
            </div>

            <!-- Network & Block I/O Stats (2 columns) -->
            <div class="grid grid-cols-2 gap-3 pt-3 border-t border-slate-100 dark:border-[#161c2d] text-[11px]">
              <!-- Network Column -->
              <div
                class="bg-slate-50/70 dark:bg-[#0c101a] p-3 rounded-xl border border-slate-200/60 dark:border-[#1b2234] space-y-1"
              >
                <div class="text-[10px] font-semibold text-slate-400 flex items-center gap-1.5">
                  <Network class="w-3.5 h-3.5 text-slate-400" />
                  <span>Network</span>
                </div>
                <div class="text-slate-700 dark:text-slate-300">
                  <span class="text-slate-400 text-[10px]">RX:</span> {{ formatRateMB(c.netRxRateMb) }}
                </div>
                <div class="text-slate-700 dark:text-slate-300">
                  <span class="text-slate-400 text-[10px]">TX:</span> {{ formatRateMB(c.netTxRateMb) }}
                </div>
              </div>

              <!-- Block I/O Column -->
              <div
                class="bg-slate-50/70 dark:bg-[#0c101a] p-3 rounded-xl border border-slate-200/60 dark:border-[#1b2234] space-y-1"
              >
                <div class="text-[10px] font-semibold text-slate-400 flex items-center gap-1.5">
                  <HardDrive class="w-3.5 h-3.5 text-slate-400" />
                  <span>Disk I/O</span>
                </div>
                <div class="text-slate-700 dark:text-slate-300">
                  <span class="text-slate-400 text-[10px]">R:</span> {{ formatRateMB(c.blockReadRateMb) }}
                </div>
                <div class="text-slate-700 dark:text-slate-300">
                  <span class="text-slate-400 text-[10px]">W:</span> {{ formatRateMB(c.blockWriteRateMb) }}
                </div>
              </div>
            </div>

            <!-- Card Footer -->
            <div
              class="flex items-center justify-between pt-3 border-t border-slate-100 dark:border-[#161c2d] text-[11px] text-slate-400"
            >
              <span class="font-mono truncate max-w-[140px]"
                >ID: {{ c.containerHostname || (c.containerId ? c.containerId.substring(0, 12) : 'N/A') }}</span
              >
              <div class="flex items-center gap-2">
                <span class="font-mono text-slate-500 dark:text-slate-400 hidden sm:inline">{{ c.ipAddress }}</span>
                <button
                  @click="openContainerHistoryModal(c)"
                  class="flex items-center gap-1 px-2 py-1 rounded-md bg-slate-50 dark:bg-[#161c2d] hover:bg-slate-100 dark:hover:bg-[#1e273c] text-slate-600 dark:text-slate-300 border border-slate-200 dark:border-[#222d42] transition cursor-pointer font-medium text-[11px]"
                  title="View metric telemetry history"
                >
                  <History class="w-3 h-3 text-slate-400" />
                  <span>History</span>
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Container Grid Pagination -->
        <div
          class="flex flex-col sm:flex-row items-center justify-between gap-3 p-4 bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1b2234] rounded-xl text-xs"
        >
          <div class="text-slate-500 dark:text-slate-400">
            Showing
            <strong class="text-slate-800 dark:text-slate-200">{{
              (containerGridPage - 1) * CONTAINER_GRID_PAGE_SIZE + 1
            }}</strong>
            to
            <strong class="text-slate-800 dark:text-slate-200">{{
              Math.min(containerGridPage * CONTAINER_GRID_PAGE_SIZE, filteredContainers.length)
            }}</strong>
            of <strong class="text-slate-800 dark:text-slate-200">{{ filteredContainers.length }}</strong> containers
          </div>

          <div class="flex items-center gap-1.5">
            <button
              type="button"
              @click="containerGridPage--"
              :disabled="containerGridPage <= 1"
              class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-[#1f283d] bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-slate-50 dark:hover:bg-[#1f283d] transition cursor-pointer flex items-center gap-1 text-xs font-medium"
            >
              <ChevronLeft class="w-3.5 h-3.5 text-slate-400" />
              <span>Prev</span>
            </button>

            <div class="flex items-center gap-1">
              <template v-for="(p, idx) in getVisiblePages(containerGridPage, containerGridTotalPages)" :key="idx">
                <span v-if="p < 0" class="px-1 text-slate-400 select-none">...</span>
                <button
                  v-else
                  type="button"
                  @click="containerGridPage = p"
                  :class="[
                    containerGridPage === p
                      ? 'bg-blue-600 text-white font-bold border-blue-600 shadow-xs'
                      : 'bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 border border-slate-200 dark:border-[#1f283d] hover:bg-slate-50 dark:hover:bg-[#1f283d]',
                    'min-w-7 h-7 px-2 rounded-lg text-xs flex items-center justify-center transition cursor-pointer font-medium',
                  ]"
                >
                  {{ p }}
                </button>
              </template>
            </div>

            <button
              type="button"
              @click="containerGridPage++"
              :disabled="containerGridPage >= containerGridTotalPages"
              class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-[#1f283d] bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-slate-50 dark:hover:bg-[#1f283d] transition cursor-pointer flex items-center gap-1 text-xs font-medium"
            >
              <span>Next</span>
              <ChevronRight class="w-3.5 h-3.5 text-slate-400" />
            </button>
          </div>
        </div>
      </div>

      <!-- Container Table View (Details) -->
      <div v-else class="space-y-4">
        <div
          class="overflow-x-auto bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1b2234] rounded-2xl shadow-sm"
          role="region"
          aria-label="Container metrics table, scroll horizontally for more metrics"
          tabindex="0"
        >
          <table class="w-full text-left text-xs">
            <thead
              class="bg-slate-50/80 dark:bg-[#0c101a] border-b border-slate-200 dark:border-[#1b2234] text-slate-500 dark:text-slate-400"
            >
              <tr>
                <th class="py-3 px-4 font-semibold">Container</th>
                <th class="py-3 px-3 font-semibold">Node & IP</th>
                <th class="py-3 px-3 font-semibold">Status</th>
                <th class="py-3 px-3 font-semibold">CPU %</th>
                <th class="py-3 px-3 font-semibold">Memory Usage</th>
                <th class="py-3 px-3 font-semibold">Cache</th>
                <th class="py-3 px-3 font-semibold">Network I/O</th>
                <th class="py-3 px-3 font-semibold">Block I/O</th>
                <th class="py-3 px-4 font-semibold">Container ID</th>
                <th class="py-3 px-4 font-semibold text-right">Actions</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 dark:divide-[#161c2d]">
              <tr
                v-for="c in paginatedTableContainers"
                :key="c.id"
                class="hover:bg-slate-50/60 dark:hover:bg-[#161c2d]/40 transition"
                :class="[
                  Math.max(c.cpuPct ?? 0, c.memPct ?? 0) >= criticalThreshold
                    ? 'bg-rose-50/20 dark:bg-rose-950/10'
                    : '',
                  Math.max(c.cpuPct ?? 0, c.memPct ?? 0) >= warningThreshold &&
                  Math.max(c.cpuPct ?? 0, c.memPct ?? 0) < criticalThreshold
                    ? 'bg-amber-50/20 dark:bg-amber-950/10'
                    : '',
                ]"
              >
                <!-- Container Name & Image -->
                <td class="py-3 px-4">
                  <div class="font-bold text-slate-900 dark:text-white truncate max-w-[200px]" :title="c.containerName">
                    {{ c.containerName }}
                  </div>
                  <div class="text-[10px] font-mono text-slate-500 dark:text-slate-400 truncate max-w-[220px]">
                    {{ c.imageName }}
                  </div>
                </td>

                <!-- Node & IP -->
                <td class="py-3 px-3">
                  <div class="font-semibold text-slate-800 dark:text-slate-200">{{ c.hostname }}</div>
                  <div class="text-[10px] text-slate-400 font-mono">{{ c.ipAddress }}</div>
                </td>

                <!-- Status -->
                <td class="py-3 px-3">
                  <span
                    class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[10px] font-semibold bg-emerald-50 dark:bg-emerald-950/60 text-emerald-700 dark:text-emerald-400 border border-emerald-500/20"
                  >
                    <span class="w-1.5 h-1.5 rounded-full bg-emerald-500"></span>
                    <span>Online</span>
                  </span>
                </td>

                <!-- CPU % -->
                <td class="py-3 px-3 min-w-[120px]">
                  <div class="flex items-center justify-between text-[11px] mb-1">
                    <span class="font-bold text-slate-900 dark:text-white">{{
                      c.cpuPct != null ? `${c.cpuPct.toFixed(1)}%` : '0%'
                    }}</span>
                  </div>
                  <div class="h-1.5 w-full bg-slate-100 dark:bg-slate-800 rounded-full overflow-hidden">
                    <div
                      class="h-full rounded-full transition-all duration-300"
                      :class="getBarColor(c.cpuPct)"
                      :style="{ width: `${Math.min(100, Math.max(0, c.cpuPct ?? 0))}%` }"
                    ></div>
                  </div>
                </td>

                <!-- Memory Usage -->
                <td class="py-3 px-3 min-w-[140px]">
                  <div class="flex items-center justify-between text-[11px] mb-1">
                    <span class="font-bold text-slate-900 dark:text-white">{{
                      c.memPct != null ? `${c.memPct.toFixed(1)}%` : '0%'
                    }}</span>
                    <span class="text-[10px] text-slate-400">{{ formatBytesHuman(c.memUsageBytes) }}</span>
                  </div>
                  <div class="h-1.5 w-full bg-slate-100 dark:bg-slate-800 rounded-full overflow-hidden">
                    <div
                      class="h-full rounded-full transition-all duration-300"
                      :class="getBarColor(c.memPct)"
                      :style="{ width: `${Math.min(100, Math.max(0, c.memPct ?? 0))}%` }"
                    ></div>
                  </div>
                  <div class="text-[10px] text-slate-400 mt-0.5">Limit: {{ formatBytesHuman(c.memLimitBytes) }}</div>
                </td>

                <!-- Cache -->
                <td class="py-3 px-3 text-slate-600 dark:text-slate-300">
                  {{ formatBytesHuman(c.memCacheBytes) }}
                </td>

                <!-- Network I/O -->
                <td class="py-3 px-3">
                  <div class="text-slate-700 dark:text-slate-300 whitespace-nowrap">
                    <span class="text-slate-400 text-[10px]">RX:</span> {{ formatRateMB(c.netRxRateMb) }}
                  </div>
                  <div class="text-slate-700 dark:text-slate-300 whitespace-nowrap">
                    <span class="text-slate-400 text-[10px]">TX:</span> {{ formatRateMB(c.netTxRateMb) }}
                  </div>
                </td>

                <!-- Block I/O -->
                <td class="py-3 px-3">
                  <div class="text-slate-700 dark:text-slate-300 whitespace-nowrap">
                    <span class="text-slate-400 text-[10px]">R:</span> {{ formatRateMB(c.blockReadRateMb) }}
                  </div>
                  <div class="text-slate-700 dark:text-slate-300 whitespace-nowrap">
                    <span class="text-slate-400 text-[10px]">W:</span> {{ formatRateMB(c.blockWriteRateMb) }}
                  </div>
                </td>

                <!-- Container ID -->
                <td class="py-3 px-4 font-mono text-slate-500 dark:text-slate-400 text-[11px]">
                  {{ c.containerHostname || (c.containerId ? c.containerId.substring(0, 12) : 'N/A') }}
                </td>

                <!-- Actions -->
                <td class="py-3 px-4 text-right">
                  <button
                    @click="openContainerHistoryModal(c)"
                    class="inline-flex items-center gap-1 px-2.5 py-1 text-xs rounded-lg border border-slate-200 dark:border-[#1f283d] bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-[#1e273c] transition cursor-pointer font-medium"
                    title="View metric telemetry history"
                  >
                    <History class="w-3.5 h-3.5 text-slate-400" />
                    <span>History</span>
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Container Table Pagination -->
        <div
          class="flex flex-col sm:flex-row items-center justify-between gap-3 p-4 bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1b2234] rounded-xl text-xs"
        >
          <div class="text-slate-500 dark:text-slate-400">
            Showing
            <strong class="text-slate-800 dark:text-slate-200">{{
              (containerTablePage - 1) * CONTAINER_TABLE_PAGE_SIZE + 1
            }}</strong>
            to
            <strong class="text-slate-800 dark:text-slate-200">{{
              Math.min(containerTablePage * CONTAINER_TABLE_PAGE_SIZE, filteredContainers.length)
            }}</strong>
            of <strong class="text-slate-800 dark:text-slate-200">{{ filteredContainers.length }}</strong> containers
          </div>

          <div class="flex items-center gap-1.5">
            <button
              type="button"
              @click="containerTablePage--"
              :disabled="containerTablePage <= 1"
              class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-[#1f283d] bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-slate-50 dark:hover:bg-[#1f283d] transition cursor-pointer flex items-center gap-1 text-xs font-medium"
            >
              <ChevronLeft class="w-3.5 h-3.5 text-slate-400" />
              <span>Prev</span>
            </button>

            <div class="flex items-center gap-1">
              <template v-for="(p, idx) in getVisiblePages(containerTablePage, containerTableTotalPages)" :key="idx">
                <span v-if="p < 0" class="px-1 text-slate-400 select-none">...</span>
                <button
                  v-else
                  type="button"
                  @click="containerTablePage = p"
                  :class="[
                    containerTablePage === p
                      ? 'bg-blue-600 text-white font-bold border-blue-600 shadow-xs'
                      : 'bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 border border-slate-200 dark:border-[#1f283d] hover:bg-slate-50 dark:hover:bg-[#1f283d]',
                    'min-w-7 h-7 px-2 rounded-lg text-xs flex items-center justify-center transition cursor-pointer font-medium',
                  ]"
                >
                  {{ p }}
                </button>
              </template>
            </div>

            <button
              type="button"
              @click="containerTablePage++"
              :disabled="containerTablePage >= containerTableTotalPages"
              class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-[#1f283d] bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-slate-50 dark:hover:bg-[#1f283d] transition cursor-pointer flex items-center gap-1 text-xs font-medium"
            >
              <span>Next</span>
              <ChevronRight class="w-3.5 h-3.5 text-slate-400" />
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- ===================================================================== -->
    <!-- MODAL 1: VIEW HISTORY (Interactive Line Charts with ECharts)         -->
    <!-- ===================================================================== -->
    <div
      v-if="showHistoryModal && historyTarget"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-4xl shadow-2xl p-6 space-y-4"
      >
        <!-- Modal Header -->
        <div class="flex items-center justify-between border-b border-slate-100 dark:border-[#1b2234] pb-3">
          <div>
            <h3 class="text-base font-bold text-slate-900 dark:text-white">
              Telemetry History: {{ historyTarget.name }}
            </h3>
            <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              {{ historyTarget.subtext }}
            </p>
          </div>
          <button
            @click="closeHistoryModal"
            class="p-1 rounded-lg text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 hover:bg-slate-100 dark:hover:bg-[#192236] transition cursor-pointer"
          >
            <X class="w-5 h-5" />
          </button>
        </div>

        <!-- Controls: Time Range & Metric Selector -->
        <div class="flex flex-col sm:flex-row items-stretch sm:items-center justify-between gap-3">
          <!-- Metric Tabs -->
          <div class="flex items-center gap-1 bg-slate-100 dark:bg-[#161c2d] p-1 rounded-lg">
            <button
              @click="historyActiveMetric = 'cpu'"
              :class="
                historyActiveMetric === 'cpu'
                  ? 'bg-white dark:bg-[#1f283d] text-slate-900 dark:text-white shadow-xs font-semibold'
                  : 'text-slate-500 dark:text-slate-400'
              "
              class="px-3 py-1 text-xs rounded-md transition cursor-pointer"
            >
              CPU Usage
            </button>
            <button
              @click="historyActiveMetric = 'memory'"
              :class="
                historyActiveMetric === 'memory'
                  ? 'bg-white dark:bg-[#1f283d] text-slate-900 dark:text-white shadow-xs font-semibold'
                  : 'text-slate-500 dark:text-slate-400'
              "
              class="px-3 py-1 text-xs rounded-md transition cursor-pointer"
            >
              Memory Usage
            </button>
            <button
              @click="historyActiveMetric = 'disk'"
              :class="
                historyActiveMetric === 'disk'
                  ? 'bg-white dark:bg-[#1f283d] text-slate-900 dark:text-white shadow-xs font-semibold'
                  : 'text-slate-500 dark:text-slate-400'
              "
              class="px-3 py-1 text-xs rounded-md transition cursor-pointer"
            >
              {{ historyTarget?.type === 'container' ? 'Block I/O' : 'Disk Usage' }}
            </button>
            <button
              @click="historyActiveMetric = 'network'"
              :class="
                historyActiveMetric === 'network'
                  ? 'bg-white dark:bg-[#1f283d] text-slate-900 dark:text-white shadow-xs font-semibold'
                  : 'text-slate-500 dark:text-slate-400'
              "
              class="px-3 py-1 text-xs rounded-md transition cursor-pointer"
            >
              Network (MB/s)
            </button>
          </div>

          <!-- Time Range Selector -->
          <div class="flex items-center gap-1 bg-slate-100 dark:bg-[#161c2d] p-1 rounded-lg self-end sm:self-auto">
            <button
              v-for="r in ['1h', '6h', '24h', '7d'] as const"
              :key="r"
              @click="historyTimeRange = r"
              :class="
                historyTimeRange === r
                  ? 'bg-white dark:bg-[#1f283d] text-slate-900 dark:text-white shadow-xs font-semibold'
                  : 'text-slate-500 dark:text-slate-400'
              "
              class="px-2.5 py-1 text-xs rounded-md transition cursor-pointer"
            >
              {{ r }}
            </button>
          </div>
        </div>

        <!-- ECharts Canvas Container -->
        <div
          class="relative bg-slate-50 dark:bg-[#0a0f1d] border border-slate-200 dark:border-[#1b2234] rounded-xl p-3 min-h-[340px] flex items-center justify-center"
        >
          <div
            v-show="loadingHistory"
            class="absolute inset-0 flex items-center justify-center bg-white/60 dark:bg-black/60 z-10 rounded-xl"
          >
            <RefreshCw class="w-6 h-6 animate-spin text-blue-500" />
          </div>
          <div ref="chartDomRef" class="w-full h-[320px]"></div>
        </div>

        <div class="flex items-center justify-between text-[11px] text-slate-400">
          <span
            >Target: <code>{{ historyTarget?.targetInfo }}</code></span
          >
          <button
            @click="closeHistoryModal"
            class="px-4 py-1.5 bg-slate-200 dark:bg-[#1a2337] hover:bg-slate-300 dark:hover:bg-[#222d46] text-slate-800 dark:text-slate-200 rounded-lg text-xs font-semibold transition cursor-pointer"
          >
            Close
          </button>
        </div>
      </div>
    </div>

    <!-- ===================================================================== -->
    <!-- MODAL 2: SYNC FROM REMOTE HOSTS                                       -->
    <!-- ===================================================================== -->
    <div
      v-if="showSyncModal"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-md shadow-2xl p-5 space-y-4"
      >
        <div class="flex items-center justify-between border-b border-slate-100 dark:border-[#1b2234] pb-3">
          <div>
            <h3 class="text-sm font-bold text-slate-900 dark:text-white">Sync Remote Hosts</h3>
            <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              Import configured servers from Remote Host into Monitoring Instances with automatic SSH telemetry
              collection.
            </p>
          </div>
          <button @click="showSyncModal = false" class="text-slate-400 hover:text-slate-200 cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>

        <div v-if="loadingRemoteHosts" class="py-8 text-center">
          <RefreshCw class="w-5 h-5 animate-spin mx-auto text-blue-500" />
          <p class="text-xs text-slate-400 mt-2">Loading remote hosts...</p>
        </div>

        <div v-else-if="remoteHostsList.length === 0" class="py-6 text-center text-xs text-slate-400">
          No remote hosts found to sync.
        </div>

        <div v-else class="max-h-60 overflow-y-auto space-y-2 pr-1">
          <div class="flex items-center justify-between text-xs text-slate-500 pb-1">
            <span>Select Hosts to Sync:</span>
            <button
              @click="
                selectedSyncHosts =
                  selectedSyncHosts.length === remoteHostsList.length ? [] : remoteHostsList.map((h) => h.id)
              "
              class="text-blue-600 dark:text-[#95CCDD] hover:underline cursor-pointer"
            >
              {{ selectedSyncHosts.length === remoteHostsList.length ? 'Deselect All' : 'Select All' }}
            </button>
          </div>

          <label
            v-for="h in remoteHostsList"
            :key="h.id"
            class="flex items-center gap-3 p-2.5 rounded-lg border border-slate-200 dark:border-[#1b2234] hover:bg-slate-50 dark:hover:bg-[#161c2d] cursor-pointer transition text-xs"
          >
            <input
              type="checkbox"
              :value="h.id"
              v-model="selectedSyncHosts"
              class="rounded text-blue-600 focus:ring-0 cursor-pointer"
            />
            <div class="flex-1 min-w-0">
              <div class="font-bold text-slate-900 dark:text-white truncate">{{ h.name }}</div>
              <div class="text-[11px] text-slate-400 font-mono">{{ h.host }}:{{ h.port }}</div>
            </div>
            <span
              v-if="h.groupName"
              class="text-[10px] px-1.5 py-0.5 rounded bg-slate-100 dark:bg-[#192236] text-slate-500"
            >
              {{ h.groupName }}
            </span>
          </label>
        </div>

        <div class="flex items-center justify-end gap-2 pt-2 border-t border-slate-100 dark:border-[#1b2234]">
          <button
            @click="showSyncModal = false"
            class="px-3 py-1.5 text-xs text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white cursor-pointer"
          >
            Cancel
          </button>
          <button
            @click="executeSync"
            :disabled="syncing || selectedSyncHosts.length === 0"
            class="px-4 py-1.5 bg-blue-600 hover:bg-blue-500 text-white rounded-lg text-xs font-bold transition cursor-pointer disabled:opacity-50"
          >
            {{ syncing ? 'Syncing...' : `Sync ${selectedSyncHosts.length} Host(s)` }}
          </button>
        </div>
      </div>
    </div>

    <!-- ===================================================================== -->
    <!-- MODAL 3: ADD / EDIT MANUAL HOST                                       -->
    <!-- ===================================================================== -->
    <div
      v-if="showInstanceModal"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-lg shadow-2xl p-5 space-y-4"
      >
        <div class="flex items-center justify-between border-b border-slate-100 dark:border-[#1b2234] pb-3">
          <h3 class="text-sm font-bold text-slate-900 dark:text-white">
            {{ isEditing ? 'Edit Monitoring Instance' : 'Add New Host' }}
          </h3>
          <button @click="showInstanceModal = false" class="text-slate-400 hover:text-slate-200 cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>

        <!-- Telemetry Method Selector at Top (SSH, Prometheus or Zabbix) -->
        <div
          class="bg-slate-50 dark:bg-[#0c101c] p-3 rounded-xl border border-slate-200 dark:border-[#1f283d] space-y-2"
        >
          <label class="block text-slate-800 dark:text-slate-200 font-bold text-xs">
            Telemetry Collection Method
          </label>
          <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
            <label
              class="flex items-center gap-2 p-2.5 rounded-lg border cursor-pointer transition text-xs"
              :class="
                instanceForm.metricSource === 'ssh'
                  ? 'bg-blue-50/70 dark:bg-blue-950/40 border-blue-400 dark:border-blue-700 text-blue-700 dark:text-blue-300 font-semibold'
                  : 'border-slate-200 dark:border-[#1f283d] text-slate-600 dark:text-slate-400 hover:bg-white dark:hover:bg-[#141b2a]'
              "
            >
              <input type="radio" value="ssh" v-model="instanceForm.metricSource" class="text-blue-600 focus:ring-0" />
              <span>SSH Connections</span>
            </label>

            <label
              class="flex items-center gap-2 p-2.5 rounded-lg border cursor-pointer transition text-xs"
              :class="
                instanceForm.metricSource === 'prometheus'
                  ? 'bg-blue-50/70 dark:bg-blue-950/40 border-blue-400 dark:border-blue-700 text-blue-700 dark:text-blue-300 font-semibold'
                  : 'border-slate-200 dark:border-[#1f283d] text-slate-600 dark:text-slate-400 hover:bg-white dark:hover:bg-[#141b2a]'
              "
            >
              <input
                type="radio"
                value="prometheus"
                v-model="instanceForm.metricSource"
                class="text-blue-600 focus:ring-0"
              />
              <span>Prometheus</span>
            </label>

            <label
              class="flex items-center gap-2 p-2.5 rounded-lg border cursor-pointer transition text-xs"
              :class="
                instanceForm.metricSource === 'zabbix'
                  ? 'bg-blue-50/70 dark:bg-blue-950/40 border-blue-400 dark:border-blue-700 text-blue-700 dark:text-blue-300 font-semibold'
                  : 'border-slate-200 dark:border-[#1f283d] text-slate-600 dark:text-slate-400 hover:bg-white dark:hover:bg-[#141b2a]'
              "
            >
              <input
                type="radio"
                value="zabbix"
                v-model="instanceForm.metricSource"
                class="text-blue-600 focus:ring-0"
              />
              <span>Zabbix</span>
            </label>
          </div>
          <p class="text-[11px] text-slate-500 dark:text-slate-400">
            <span v-if="instanceForm.metricSource === 'ssh'">
              Collects CPU, RAM, Disk, and Load averages directly via SSH commands. No Prometheus agent needed.
            </span>
            <span v-else-if="instanceForm.metricSource === 'zabbix'">
              Reads monitored items from the active Zabbix server using the host's linked templates (Linux/Windows agent
              and SNMP/ICMP network). Match by IP address, technical hostname, or visible name.
            </span>
            <span v-else> Scrapes metrics from OpenTelemetry Collector or Prometheus Node Exporter endpoints. </span>
          </p>
        </div>

        <div
          v-if="instanceForm.metricSource === 'zabbix'"
          class="bg-slate-50/50 dark:bg-[#0c101c]/50 p-2.5 rounded-xl border border-slate-200/80 dark:border-[#1f283d] text-xs space-y-1.5"
        >
          <div class="flex items-center justify-between">
            <label class="block text-slate-700 dark:text-slate-300 font-semibold">Zabbix Host</label>
            <button
              type="button"
              @click="fetchZabbixHostsList"
              :disabled="loadingZabbixHosts"
              class="text-[10px] text-blue-600 dark:text-blue-400 hover:underline flex items-center gap-0.5 cursor-pointer disabled:opacity-50"
            >
              <RefreshCw class="w-2.5 h-2.5" :class="{ 'animate-spin': loadingZabbixHosts }" />
              <span>Refresh</span>
            </button>
          </div>
          <select
            v-model="selectedZabbixHostId"
            @change="onZabbixHostPick"
            :disabled="loadingZabbixHosts || zabbixHostsList.length === 0"
            class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 text-xs disabled:opacity-50"
          >
            <option value="">
              {{
                loadingZabbixHosts
                  ? 'Loading Zabbix hosts...'
                  : zabbixHostsList.length
                    ? '-- Select Zabbix host --'
                    : 'No Zabbix hosts available'
              }}
            </option>
            <option v-for="h in zabbixHostsList" :key="h.hostId" :value="h.hostId">
              {{ h.name }} — {{ h.host }}{{ h.ip ? ` (${h.ip})` : '' }}
            </option>
          </select>
          <span v-if="zabbixHostsError" class="text-[10px] text-rose-500 block">{{ zabbixHostsError }}</span>
          <span v-else class="text-[10px] text-slate-400 block">
            Picking a host fills IP address, technical hostname and name. Standard Linux/Windows agent items and SNMP
            interface/ICMP items are mapped automatically; anything the template does not provide shows as N/A.
          </span>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
          <!-- Linked Remote Host (SSH) - Optional Link to Remote Server -->
          <div
            v-if="instanceForm.metricSource === 'ssh'"
            class="sm:col-span-2 bg-slate-50/50 dark:bg-[#0c101c]/50 p-2.5 rounded-xl border border-slate-200/80 dark:border-[#1f283d]"
          >
            <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">
              Linked Remote Host (Optional)
            </label>
            <select
              v-model="instanceForm.remoteHostId"
              @change="onRemoteHostSelect(instanceForm.remoteHostId)"
              class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 text-xs"
            >
              <option value="">-- None / Standalone SSH Host --</option>
              <option v-for="h in remoteHostsList" :key="h.id" :value="h.id">
                {{ h.name }} ({{ h.host }}:{{ h.port }})
              </option>
            </select>
            <span class="text-[10px] text-slate-400 mt-1 block">
              Optional: Select an existing server from Remote Server to auto-fill details, or enter SSH credentials
              manually below.
            </span>
          </div>

          <!-- Name -->
          <div>
            <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">Instance Name *</label>
            <input
              v-model="instanceForm.name"
              type="text"
              placeholder="e.g. debian-prod-01"
              class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500"
            />
          </div>

          <!-- Type -->
          <div>
            <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">Instance Type</label>
            <select
              v-model="instanceForm.instanceType"
              class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500"
            >
              <option value="vm-linux">VM Linux</option>
              <option value="vm-windows">VM Windows</option>
              <option value="docker">Docker Container</option>
            </select>
          </div>

          <!-- Hostname -->
          <div>
            <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">Hostname (Optional)</label>
            <input
              v-model="instanceForm.hostname"
              type="text"
              placeholder="e.g. yggdrasil, agent-node"
              class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 font-mono text-xs"
            />
          </div>

          <!-- IP Address -->
          <div>
            <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">IP Address / Host *</label>
            <input
              v-model="instanceForm.ipAddress"
              type="text"
              placeholder="e.g. 10.20.3.29"
              class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 font-mono text-xs"
            />
          </div>

          <!-- SSH Connection Credentials (Port, Username, Auth Type, Password/Key) -->
          <div
            v-if="instanceForm.metricSource === 'ssh'"
            class="sm:col-span-2 space-y-3 bg-slate-50/50 dark:bg-[#0c101c]/50 p-3 rounded-xl border border-slate-200/80 dark:border-[#1f283d]"
          >
            <div class="flex items-center justify-between">
              <span class="font-bold text-slate-800 dark:text-slate-200 text-xs">SSH Connection Credentials</span>
              <span class="text-[10px] text-slate-400">Agentless SSH telemetry collection</span>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <!-- SSH Port -->
              <div>
                <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">SSH Port</label>
                <input
                  v-model.number="instanceForm.sshPort"
                  type="number"
                  placeholder="22"
                  class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 font-mono text-xs"
                />
              </div>

              <!-- SSH Username -->
              <div>
                <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">SSH Username</label>
                <input
                  v-model="instanceForm.sshUser"
                  type="text"
                  placeholder="e.g. root"
                  class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 font-mono text-xs"
                />
              </div>

              <!-- SSH Auth Type -->
              <div>
                <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">Auth Method</label>
                <select
                  v-model="instanceForm.sshAuthType"
                  class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 text-xs"
                >
                  <option value="password">Password</option>
                  <option value="key">Private Key</option>
                </select>
              </div>
            </div>

            <!-- Password input (if authType === 'password') -->
            <div v-if="instanceForm.sshAuthType === 'password'">
              <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">SSH Password</label>
              <div class="relative">
                <input
                  v-model="instanceForm.sshPassword"
                  :type="showSshPassword ? 'text' : 'password'"
                  :placeholder="
                    instanceForm.remoteHostId
                      ? 'Leave blank to use saved credentials, or enter new password'
                      : 'Enter SSH password'
                  "
                  class="w-full pl-3 pr-9 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 font-mono text-xs"
                />
                <button
                  type="button"
                  @click="showSshPassword = !showSshPassword"
                  class="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer"
                >
                  <EyeOff v-if="showSshPassword" class="w-3.5 h-3.5" />
                  <Eye v-else class="w-3.5 h-3.5" />
                </button>
              </div>
            </div>

            <!-- Key input (if authType === 'key') -->
            <div v-else>
              <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">SSH Private Key</label>
              <textarea
                v-model="instanceForm.sshKey"
                rows="3"
                :placeholder="
                  instanceForm.remoteHostId
                    ? 'Leave blank to use saved key, or paste new key'
                    : '-----BEGIN OPENSSH PRIVATE KEY-----\n...\n-----END OPENSSH PRIVATE KEY-----'
                "
                class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 font-mono text-xs resize-none"
              ></textarea>
            </div>
          </div>

          <!-- Port - ONLY shown for Prometheus -->
          <div v-if="instanceForm.metricSource === 'prometheus'">
            <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">OTel Exporter Port</label>
            <input
              v-model.number="instanceForm.port"
              type="number"
              placeholder="8889"
              class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 font-mono text-xs"
            />
          </div>

          <!-- Group -->
          <div>
            <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">Group</label>
            <input
              v-model="instanceForm.groupName"
              type="text"
              placeholder="Default"
              class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500"
            />
          </div>

          <!-- Tags -->
          <div :class="instanceForm.metricSource === 'ssh' ? 'sm:col-span-2' : ''">
            <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">Tags (comma-separated)</label>
            <input
              v-model="instanceForm.tags"
              type="text"
              placeholder="prod, node, dc-1"
              class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500"
            />
          </div>

          <!-- Prometheus Target Override - ONLY shown for Prometheus -->
          <div v-if="instanceForm.metricSource === 'prometheus'" class="sm:col-span-2">
            <label class="block text-slate-700 dark:text-slate-300 font-semibold mb-1">
              Prometheus Target Override (Optional)
            </label>
            <input
              v-model="instanceForm.prometheusTarget"
              type="text"
              placeholder="e.g. 10.20.3.36:8889 (leave blank for automatic matching)"
              class="w-full px-3 py-2 bg-white dark:bg-[#0c101c] border border-slate-200 dark:border-[#1f283d] rounded-lg text-slate-900 dark:text-white focus:outline-none focus:border-blue-500"
            />
            <span class="text-[10px] text-slate-400 mt-1 block">
              Leave blank to automatically match metrics by IP:Port or Hostname from Prometheus.
            </span>
          </div>

          <!-- Visibility & Alert -->
          <div class="flex items-center gap-4 sm:col-span-2 pt-1">
            <label class="flex items-center gap-2 cursor-pointer">
              <input type="radio" value="public" v-model="instanceForm.visibility" class="text-blue-600 focus:ring-0" />
              <span class="text-slate-800 dark:text-slate-200">Public (All Users)</span>
            </label>
            <label class="flex items-center gap-2 cursor-pointer">
              <input
                type="radio"
                value="private"
                v-model="instanceForm.visibility"
                class="text-blue-600 focus:ring-0"
              />
              <span class="text-slate-800 dark:text-slate-200">Private (Owner & Shared only)</span>
            </label>
          </div>
        </div>

        <div class="flex items-center justify-end gap-2 pt-2 border-t border-slate-100 dark:border-[#1b2234]">
          <button
            @click="showInstanceModal = false"
            class="px-3 py-1.5 text-xs text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white cursor-pointer"
          >
            Cancel
          </button>
          <button
            @click="saveInstance"
            :disabled="savingInstance"
            class="px-4 py-1.5 bg-blue-600 hover:bg-blue-500 text-white rounded-lg text-xs font-bold transition cursor-pointer disabled:opacity-50"
          >
            {{ savingInstance ? 'Saving...' : isEditing ? 'Save Changes' : 'Create Instance' }}
          </button>
        </div>
      </div>
    </div>

    <!-- ===================================================================== -->
    <!-- MODAL 4: GRANULAR SHARING (RBAC)                                      -->
    <!-- ===================================================================== -->
    <div
      v-if="showShareModal && sharingInstance"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-md shadow-2xl p-5 space-y-4"
      >
        <div class="flex items-center justify-between border-b border-slate-100 dark:border-[#1b2234] pb-3">
          <div>
            <h3 class="text-sm font-bold text-slate-900 dark:text-white">Share Instance: {{ sharingInstance.name }}</h3>
            <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              Granular access control (Owner: {{ sharingInstance.ownerUsername || 'Admin' }})
            </p>
          </div>
          <button @click="showShareModal = false" class="text-slate-400 hover:text-slate-200 cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>

        <!-- Add Share Row -->
        <div
          class="p-3 bg-slate-50 dark:bg-[#0c101c] rounded-xl border border-slate-200/80 dark:border-[#1b2234] space-y-2"
        >
          <div class="text-xs font-semibold text-slate-800 dark:text-slate-200">Share with User</div>
          <div class="flex items-center gap-2">
            <select
              v-model="selectedShareUser"
              class="flex-1 px-2.5 py-1.5 text-xs bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#222c42] rounded-lg text-slate-800 dark:text-slate-200 focus:outline-none"
            >
              <option value="" disabled>Select User...</option>
              <option
                v-for="u in availableUsers"
                :key="u.id"
                :value="u.id"
                :disabled="instanceShares.some((s) => s.userId === u.id)"
              >
                {{ u.username }} ({{ u.role }})
              </option>
            </select>

            <select
              v-model="selectedSharePerm"
              class="w-24 px-2 py-1.5 text-xs bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#222c42] rounded-lg text-slate-800 dark:text-slate-200 focus:outline-none"
            >
              <option value="read">Read</option>
              <option value="manage">Manage</option>
            </select>

            <button
              @click="executeAddShare"
              :disabled="!selectedShareUser || sharingActionLoading"
              class="px-3 py-1.5 bg-blue-600 hover:bg-blue-500 text-white rounded-lg text-xs font-semibold disabled:opacity-50 cursor-pointer"
            >
              Share
            </button>
          </div>
        </div>

        <!-- Active Shares List -->
        <div class="space-y-1.5 max-h-48 overflow-y-auto">
          <div class="text-xs font-semibold text-slate-500 mb-1">Active Shares</div>
          <div v-if="instanceShares.length === 0" class="text-xs text-slate-400 py-3 text-center">
            No specific user shares assigned.
          </div>
          <div
            v-for="s in instanceShares"
            :key="s.id"
            class="flex items-center justify-between p-2.5 rounded-lg border border-slate-100 dark:border-[#1b2234] text-xs bg-white dark:bg-[#111624]"
          >
            <div>
              <div class="font-bold text-slate-900 dark:text-white">{{ s.username }}</div>
              <div class="text-[10px] text-slate-400">
                Permission: <strong class="text-slate-600 dark:text-slate-300 uppercase">{{ s.permission }}</strong>
              </div>
            </div>
            <button
              @click="executeRevokeShare(s.userId)"
              class="p-1 text-rose-500 hover:text-rose-600 dark:hover:text-rose-400 rounded cursor-pointer"
              title="Revoke Share"
            >
              <Trash2 class="w-3.5 h-3.5" />
            </button>
          </div>
        </div>

        <div class="flex justify-end pt-2 border-t border-slate-100 dark:border-[#1b2234]">
          <button
            @click="showShareModal = false"
            class="px-4 py-1.5 bg-slate-200 dark:bg-[#1a2337] text-slate-800 dark:text-slate-200 rounded-lg text-xs font-semibold transition cursor-pointer"
          >
            Done
          </button>
        </div>
      </div>
    </div>

    <!-- ===================================================================== -->
    <!-- MODAL 5: STANDARD HCP DELETE CONFIRMATION POPUP (AGENTS.md)          -->
    <!-- ===================================================================== -->
    <div
      v-if="showDeleteModal && instanceToDelete"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-sm shadow-2xl p-5 space-y-4 text-center"
      >
        <!-- Red circle trash icon -->
        <div class="w-12 h-12 rounded-full bg-rose-500/10 text-rose-500 flex items-center justify-center mx-auto">
          <Trash2 class="w-6 h-6" />
        </div>

        <div class="space-y-1">
          <h3 class="text-sm font-bold text-slate-900 dark:text-white">Delete Monitoring Instance?</h3>
          <p class="text-xs text-slate-500 dark:text-slate-400">
            Are you sure you want to remove
            <strong class="text-slate-800 dark:text-slate-200">{{ instanceToDelete.name }}</strong>? This action cannot
            be undone.
          </p>
        </div>

        <div class="flex items-center justify-center gap-2 pt-2">
          <button
            @click="showDeleteModal = false"
            class="px-3 py-1.5 text-xs text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white cursor-pointer"
          >
            Cancel
          </button>
          <button
            @click="executeDelete"
            :disabled="deleting"
            class="px-4 py-1.5 bg-rose-600 hover:bg-rose-500 text-white rounded-lg text-xs font-bold transition cursor-pointer disabled:opacity-50"
          >
            {{ deleting ? 'Deleting...' : 'Confirm Delete' }}
          </button>
        </div>
      </div>
    </div>

    <!-- ===================================================================== -->
    <!-- MODAL 6: MONITORING SETTINGS & ALERT THRESHOLDS                         -->
    <!-- ===================================================================== -->
    <div
      v-if="showSettingsModal"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-lg shadow-2xl p-6 space-y-4 font-sans"
      >
        <!-- Header -->
        <div class="flex items-center justify-between border-b border-slate-100 dark:border-[#1b2234] pb-3">
          <div>
            <h3 class="text-sm font-bold text-slate-900 dark:text-white">Monitoring Settings</h3>
            <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              Applies globally to both Server and Docker Container monitoring.
            </p>
          </div>
          <button
            @click="showSettingsModal = false"
            class="p-1 rounded-lg text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 hover:bg-slate-100 dark:hover:bg-[#192236] transition cursor-pointer"
          >
            <X class="w-4 h-4" />
          </button>
        </div>

        <!-- Settings Content -->
        <div class="space-y-4 text-xs">
          <!-- 1. Auto Refresh Interval Selector -->
          <div
            class="p-3.5 rounded-xl bg-slate-50/80 dark:bg-[#0c101c] border border-slate-200 dark:border-[#1b2234] space-y-2.5"
          >
            <div class="flex items-center justify-between">
              <label class="font-bold text-slate-800 dark:text-slate-200 flex items-center gap-1.5">
                <RefreshCw class="w-3.5 h-3.5 text-slate-400" />
                <span>Auto Refresh Rate (Polling Engine)</span>
              </label>
              <span class="font-mono text-xs font-semibold text-blue-600 dark:text-blue-400">
                {{
                  pendingAutoRefresh === 0
                    ? 'Paused (Manual)'
                    : pendingAutoRefresh < 60
                      ? `${pendingAutoRefresh}s`
                      : `${pendingAutoRefresh / 60}m`
                }}
              </span>
            </div>

            <!-- Interval Buttons -->
            <div class="grid grid-cols-2 sm:grid-cols-5 gap-1.5">
              <button
                v-for="opt in [
                  { sec: 15, label: '15s', desc: 'Fast' },
                  { sec: 30, label: '30s', desc: 'Default' },
                  { sec: 60, label: '1m', desc: 'Standard' },
                  { sec: 300, label: '5m', desc: 'Eco' },
                  { sec: 0, label: 'Pause', desc: 'Manual' },
                ]"
                :key="opt.sec"
                type="button"
                @click="pendingAutoRefresh = opt.sec"
                :class="[
                  pendingAutoRefresh === opt.sec
                    ? 'bg-blue-600 text-white font-bold border-blue-600 shadow-xs'
                    : 'bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 border border-slate-200 dark:border-[#1f283d] hover:bg-slate-50 dark:hover:bg-[#1f283d]',
                  'py-2 px-1 text-center rounded-lg border text-xs transition cursor-pointer flex flex-col items-center justify-center',
                ]"
              >
                <span class="text-xs">{{ opt.label }}</span>
                <span class="text-[10px] opacity-75 font-normal">{{ opt.desc }}</span>
              </button>
            </div>
            <p class="text-[11px] text-slate-500 dark:text-slate-400 leading-relaxed">
              Synchronizes browser metric updates and background Prometheus queue engine polling for both Servers &
              Containers.
            </p>
          </div>

          <!-- 2. Warning Threshold Input -->
          <div
            class="p-3.5 rounded-xl bg-amber-50/50 dark:bg-amber-950/20 border border-amber-200 dark:border-amber-900/50 space-y-2.5"
          >
            <div class="flex items-center justify-between">
              <div class="flex items-center gap-2">
                <span class="w-2.5 h-2.5 rounded-full bg-amber-500"></span>
                <label class="font-bold text-slate-800 dark:text-slate-200"> Warning Threshold </label>
              </div>
              <div class="flex items-center gap-1">
                <input
                  v-model.number="editWarningThreshold"
                  type="number"
                  min="30"
                  max="95"
                  class="w-16 px-2 py-1 text-xs text-right font-mono font-bold bg-white dark:bg-[#161c2d] border border-amber-300 dark:border-amber-800 rounded-lg text-amber-700 dark:text-amber-400 focus:outline-none focus:ring-1 focus:ring-amber-500"
                />
                <span class="font-bold text-slate-500">%</span>
              </div>
            </div>
            <input
              v-model.number="editWarningThreshold"
              type="range"
              min="30"
              max="95"
              step="1"
              class="w-full accent-amber-500 cursor-pointer"
            />
            <p class="text-[11px] text-slate-500 dark:text-slate-400 leading-relaxed">
              Default 80%. When CPU, Memory, or Disk exceeds this level, resources are styled in amber and elevated.
            </p>
          </div>

          <!-- 3. Critical Threshold Input -->
          <div
            class="p-3.5 rounded-xl bg-rose-50/50 dark:bg-rose-950/20 border border-rose-200 dark:border-rose-900/50 space-y-2.5"
          >
            <div class="flex items-center justify-between">
              <div class="flex items-center gap-2">
                <span class="w-2.5 h-2.5 rounded-full bg-rose-500"></span>
                <label class="font-bold text-slate-800 dark:text-slate-200"> Critical Threshold </label>
              </div>
              <div class="flex items-center gap-1">
                <input
                  v-model.number="editCriticalThreshold"
                  type="number"
                  min="40"
                  max="100"
                  class="w-16 px-2 py-1 text-xs text-right font-mono font-bold bg-white dark:bg-[#161c2d] border border-rose-300 dark:border-rose-800 rounded-lg text-rose-700 dark:text-rose-400 focus:outline-none focus:ring-1 focus:ring-rose-500"
                />
                <span class="font-bold text-slate-500">%</span>
              </div>
            </div>
            <input
              v-model.number="editCriticalThreshold"
              type="range"
              min="40"
              max="100"
              step="1"
              class="w-full accent-rose-500 cursor-pointer"
            />
            <p class="text-[11px] text-slate-500 dark:text-slate-400 leading-relaxed">
              Default 90%. When CPU, Memory, or Disk exceeds this level, resources get highest priority and are pinned
              to the top.
            </p>
          </div>

          <!-- Quick Presets -->
          <div class="flex items-center justify-between pt-1">
            <span class="text-[11px] font-medium text-slate-400">Quick Presets:</span>
            <div class="flex items-center gap-1.5">
              <button
                type="button"
                @click="applyPreset(80, 90)"
                class="px-2 py-1 rounded text-[11px] font-medium bg-slate-100 hover:bg-slate-200 dark:bg-[#161c2d] dark:hover:bg-[#1f283d] text-slate-700 dark:text-slate-300 transition cursor-pointer"
              >
                Default (80/90)
              </button>
              <button
                type="button"
                @click="applyPreset(70, 85)"
                class="px-2 py-1 rounded text-[11px] font-medium bg-slate-100 hover:bg-slate-200 dark:bg-[#161c2d] dark:hover:bg-[#1f283d] text-slate-700 dark:text-slate-300 transition cursor-pointer"
              >
                Strict (70/85)
              </button>
              <button
                type="button"
                @click="applyPreset(85, 95)"
                class="px-2 py-1 rounded text-[11px] font-medium bg-slate-100 hover:bg-slate-200 dark:bg-[#161c2d] dark:hover:bg-[#1f283d] text-slate-700 dark:text-slate-300 transition cursor-pointer"
              >
                Relaxed (85/95)
              </button>
            </div>
          </div>

          <!-- Live Threshold Impact Preview -->
          <div
            class="p-3.5 bg-slate-50 dark:bg-[#0d121f] rounded-xl border border-slate-200 dark:border-[#1b2234] space-y-2.5"
          >
            <div class="font-medium text-slate-600 dark:text-slate-400 text-xs">Live Threshold Impact Preview:</div>
            <div class="grid grid-cols-2 gap-3">
              <!-- Server Inventory Impact -->
              <div class="space-y-1.5">
                <div class="text-[11px] font-semibold text-slate-700 dark:text-slate-300 flex items-center gap-1">
                  <Server class="w-3 h-3 text-slate-400" />
                  <span>Servers ({{ instances.length }})</span>
                </div>
                <div class="grid grid-cols-3 gap-1 text-center font-mono text-xs">
                  <div
                    class="p-1.5 rounded-lg bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/40"
                  >
                    <div class="font-bold text-xs text-rose-600 dark:text-rose-400">
                      {{ previewModalCounts.server?.critical ?? 0 }}
                    </div>
                    <div class="text-[9px] text-slate-500 font-sans">Crit</div>
                  </div>
                  <div
                    class="p-1.5 rounded-lg bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-900/40"
                  >
                    <div class="font-bold text-xs text-amber-600 dark:text-amber-400">
                      {{ previewModalCounts.server?.warning ?? 0 }}
                    </div>
                    <div class="text-[9px] text-slate-500 font-sans">Warn</div>
                  </div>
                  <div
                    class="p-1.5 rounded-lg bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900/40"
                  >
                    <div class="font-bold text-xs text-emerald-600 dark:text-emerald-400">
                      {{ previewModalCounts.server?.normal ?? 0 }}
                    </div>
                    <div class="text-[9px] text-slate-500 font-sans">Norm</div>
                  </div>
                </div>
              </div>

              <!-- Docker Container Impact -->
              <div class="space-y-1.5">
                <div class="text-[11px] font-semibold text-slate-700 dark:text-slate-300 flex items-center gap-1">
                  <Layers class="w-3 h-3 text-slate-400" />
                  <span>Containers ({{ dockerContainers.length }})</span>
                </div>
                <div class="grid grid-cols-3 gap-1 text-center font-mono text-xs">
                  <div
                    class="p-1.5 rounded-lg bg-rose-50 dark:bg-rose-950/30 border border-rose-200 dark:border-rose-900/40"
                  >
                    <div class="font-bold text-xs text-rose-600 dark:text-rose-400">
                      {{ previewModalCounts.container?.critical ?? 0 }}
                    </div>
                    <div class="text-[9px] text-slate-500 font-sans">Crit</div>
                  </div>
                  <div
                    class="p-1.5 rounded-lg bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-900/40"
                  >
                    <div class="font-bold text-xs text-amber-600 dark:text-amber-400">
                      {{ previewModalCounts.container?.warning ?? 0 }}
                    </div>
                    <div class="text-[9px] text-slate-500 font-sans">Warn</div>
                  </div>
                  <div
                    class="p-1.5 rounded-lg bg-emerald-50 dark:bg-emerald-950/30 border border-emerald-200 dark:border-emerald-900/40"
                  >
                    <div class="font-bold text-xs text-emerald-600 dark:text-emerald-400">
                      {{ previewModalCounts.container?.normal ?? 0 }}
                    </div>
                    <div class="text-[9px] text-slate-500 font-sans">Norm</div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Modal Actions -->
        <div class="flex items-center justify-between pt-2 border-t border-slate-100 dark:border-[#1b2234]">
          <button
            type="button"
            @click="resetSettingsToDefault"
            class="px-3 py-1.5 text-xs text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-white transition cursor-pointer"
          >
            Reset Default
          </button>
          <div class="flex items-center gap-2">
            <button
              type="button"
              @click="showSettingsModal = false"
              class="px-3.5 py-1.5 text-xs font-medium text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-[#1a2337] rounded-lg transition cursor-pointer"
            >
              Cancel
            </button>
            <button
              type="button"
              @click="saveSettings"
              class="px-4 py-1.5 bg-blue-600 hover:bg-blue-500 text-white rounded-lg text-xs font-bold transition shadow-xs cursor-pointer"
            >
              Save & Apply
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- ===================================================================== -->
    <!-- MODAL: SHARE WALLBOARD / EMBED URL (For Slideshow & Standalone View)   -->
    <!-- ===================================================================== -->
    <div
      v-if="showEmbedModal"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-xs animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-2xl shadow-2xl p-5 space-y-4 max-h-[90vh] flex flex-col"
      >
        <!-- Modal Header -->
        <div class="flex items-center justify-between pb-3 border-b border-slate-100 dark:border-[#1b2234]">
          <div class="flex items-center gap-2">
            <Share2 class="w-4 h-4 text-slate-500 dark:text-slate-400" />
            <h3 class="text-sm font-bold text-slate-900 dark:text-white">Share Telemetry Wallboard / Embed URL</h3>
          </div>
          <button @click="showEmbedModal = false" class="text-slate-400 hover:text-slate-200 cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>

        <div class="space-y-4 overflow-y-auto flex-1 pr-1 text-xs">
          <!-- Step 1: Select Type -->
          <div class="space-y-1.5">
            <label class="font-bold text-slate-700 dark:text-slate-200">1. Target Telemetry Type</label>
            <div class="grid grid-cols-2 gap-2">
              <button
                type="button"
                @click="shareType = 'servers'"
                :class="[
                  shareType === 'servers'
                    ? 'border-blue-500 bg-blue-50/50 dark:bg-blue-950/40 text-blue-600 dark:text-blue-400 font-bold'
                    : 'border-slate-200 dark:border-[#1f283d] text-slate-600 dark:text-slate-400 hover:bg-slate-50 dark:hover:bg-[#161c2d]',
                  'p-2.5 rounded-xl border flex items-center gap-2 cursor-pointer transition text-left',
                ]"
              >
                <Server class="w-4 h-4 shrink-0" />
                <div>
                  <div class="font-semibold">Servers / Instances</div>
                  <div class="text-[10px] opacity-75">CPU, RAM, Disk, Net I/O table</div>
                </div>
              </button>

              <button
                type="button"
                @click="shareType = 'containers'"
                :class="[
                  shareType === 'containers'
                    ? 'border-blue-500 bg-blue-50/50 dark:bg-blue-950/40 text-blue-600 dark:text-blue-400 font-bold'
                    : 'border-slate-200 dark:border-[#1f283d] text-slate-600 dark:text-slate-400 hover:bg-slate-50 dark:hover:bg-[#161c2d]',
                  'p-2.5 rounded-xl border flex items-center gap-2 cursor-pointer transition text-left',
                ]"
              >
                <Box class="w-4 h-4 shrink-0" />
                <div>
                  <div class="font-semibold">Docker Containers</div>
                  <div class="text-[10px] opacity-75">Container CPU, Memory, I/O table</div>
                </div>
              </button>
            </div>
          </div>

          <!-- Step 2: Selection Mode -->
          <div class="space-y-1.5">
            <div class="flex items-center justify-between">
              <label class="font-bold text-slate-700 dark:text-slate-200">2. Item Selection</label>
              <span class="text-[11px] text-slate-400 font-mono">
                {{
                  shareType === 'servers'
                    ? `${selectedShareServerIds.length} of ${instances.length} selected`
                    : `${selectedShareContainerIds.length} of ${dockerContainers.length} selected`
                }}
              </span>
            </div>

            <div class="flex items-center gap-2 text-xs">
              <button
                type="button"
                @click="shareSelectionMode = 'all'"
                :class="[
                  shareSelectionMode === 'all'
                    ? 'bg-blue-600 text-white font-semibold'
                    : 'bg-slate-100 dark:bg-[#192236] text-slate-600 dark:text-slate-300 hover:bg-slate-200 dark:hover:bg-[#202b44]',
                  'px-3 py-1.5 rounded-lg transition cursor-pointer',
                ]"
              >
                All {{ shareType === 'servers' ? 'Servers' : 'Containers' }}
              </button>

              <button
                type="button"
                @click="shareSelectionMode = 'specific'"
                :class="[
                  shareSelectionMode === 'specific'
                    ? 'bg-blue-600 text-white font-semibold'
                    : 'bg-slate-100 dark:bg-[#192236] text-slate-600 dark:text-slate-300 hover:bg-slate-200 dark:hover:bg-[#202b44]',
                  'px-3 py-1.5 rounded-lg transition cursor-pointer',
                ]"
              >
                Select Specific Items
              </button>

              <button
                v-if="shareType === 'servers'"
                type="button"
                @click="shareSelectionMode = 'group'"
                :class="[
                  shareSelectionMode === 'group'
                    ? 'bg-blue-600 text-white font-semibold'
                    : 'bg-slate-100 dark:bg-[#192236] text-slate-600 dark:text-slate-300 hover:bg-slate-200 dark:hover:bg-[#202b44]',
                  'px-3 py-1.5 rounded-lg transition cursor-pointer',
                ]"
              >
                Filter by Group
              </button>
            </div>
          </div>

          <!-- Specific Server / Container Checklist -->
          <div
            v-if="shareSelectionMode === 'specific'"
            class="space-y-2 border border-slate-200 dark:border-[#1f283d] rounded-xl p-3 bg-slate-50/50 dark:bg-[#0c101a]"
          >
            <div class="flex items-center justify-between gap-2">
              <div class="relative flex-1">
                <Search class="w-3.5 h-3.5 absolute left-2.5 top-2.5 text-slate-400" />
                <input
                  v-model="shareItemSearch"
                  type="text"
                  placeholder="Search items by name, host, ip..."
                  class="w-full pl-8 pr-3 py-1.5 bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#1f283d] rounded-lg text-xs text-slate-800 dark:text-slate-200 focus:outline-hidden focus:ring-1 focus:ring-blue-500"
                />
              </div>
              <button
                type="button"
                @click="shareType === 'servers' ? toggleSelectAllShareServers() : toggleSelectAllShareContainers()"
                class="px-2.5 py-1.5 bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#1f283d] text-slate-600 dark:text-slate-300 rounded-lg text-xs hover:bg-slate-50 dark:hover:bg-[#1f283d] cursor-pointer whitespace-nowrap"
              >
                Toggle Select All
              </button>
            </div>

            <!-- Server items list -->
            <div
              v-if="shareType === 'servers'"
              class="max-h-48 overflow-y-auto space-y-1 divide-y divide-slate-100 dark:divide-[#161c2d]"
            >
              <label
                v-for="inst in filteredShareServers"
                :key="inst.id"
                class="flex items-center gap-2.5 py-1.5 px-2 hover:bg-white dark:hover:bg-[#141b2b] rounded-lg cursor-pointer transition select-none"
              >
                <input
                  type="checkbox"
                  :value="inst.id"
                  v-model="selectedShareServerIds"
                  class="rounded text-blue-600 focus:ring-blue-500 w-4 h-4 cursor-pointer"
                />
                <div class="flex items-center justify-between flex-1 min-w-0">
                  <div class="flex items-center gap-2 truncate">
                    <span class="font-semibold text-slate-800 dark:text-slate-200 truncate">{{ inst.name }}</span>
                    <span class="text-[10px] text-slate-400 font-mono">{{ inst.ipAddress || inst.host }}</span>
                  </div>
                  <span
                    v-if="inst.groupName"
                    class="text-[10px] px-1.5 py-0.5 rounded bg-slate-200 dark:bg-[#1f283d] text-slate-600 dark:text-slate-400 shrink-0"
                  >
                    {{ inst.groupName }}
                  </span>
                </div>
              </label>
            </div>

            <!-- Container items list -->
            <div v-else class="max-h-48 overflow-y-auto space-y-1 divide-y divide-slate-100 dark:divide-[#161c2d]">
              <label
                v-for="c in filteredShareContainers"
                :key="c.id || c.containerId"
                class="flex items-center gap-2.5 py-1.5 px-2 hover:bg-white dark:hover:bg-[#141b2b] rounded-lg cursor-pointer transition select-none"
              >
                <input
                  type="checkbox"
                  :value="c.id || c.containerId"
                  v-model="selectedShareContainerIds"
                  class="rounded text-blue-600 focus:ring-blue-500 w-4 h-4 cursor-pointer"
                />
                <div class="flex items-center justify-between flex-1 min-w-0">
                  <div class="flex items-center gap-2 truncate">
                    <span class="font-semibold text-slate-800 dark:text-slate-200 truncate">{{ c.containerName }}</span>
                    <span class="text-[10px] text-slate-400 font-mono truncate max-w-[140px]">{{ c.imageName }}</span>
                  </div>
                  <span
                    class="text-[10px] px-1.5 py-0.5 rounded bg-slate-200 dark:bg-[#1f283d] text-slate-600 dark:text-slate-400 shrink-0 font-mono"
                  >
                    {{ c.hostname }}
                  </span>
                </div>
              </label>
            </div>
          </div>

          <!-- Group Select Dropdown -->
          <div v-if="shareSelectionMode === 'group' && shareType === 'servers'" class="space-y-1">
            <label class="text-xs text-slate-600 dark:text-slate-400">Select Group:</label>
            <select
              v-model="shareGroup"
              class="w-full px-3 py-2 bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#1f283d] rounded-lg text-xs text-slate-800 dark:text-slate-200 focus:outline-hidden"
            >
              <option value="all">All Groups</option>
              <option v-for="g in groups" :key="g" :value="g">{{ g }}</option>
            </select>
          </div>

          <!-- Step 3: Settings (Title, Refresh, Theme, Token) -->
          <div class="grid grid-cols-1 sm:grid-cols-3 gap-3 pt-2 border-t border-slate-100 dark:border-[#1b2234]">
            <div class="space-y-1">
              <label class="font-semibold text-slate-700 dark:text-slate-300">Custom Title</label>
              <input
                v-model="shareTitle"
                type="text"
                placeholder="e.g. NOC Production Fleet"
                class="w-full px-3 py-1.5 bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#1f283d] rounded-lg text-xs text-slate-800 dark:text-slate-200 focus:outline-hidden"
              />
            </div>

            <div class="space-y-1">
              <label class="font-semibold text-slate-700 dark:text-slate-300">Live Auto-Refresh Interval</label>
              <select
                v-model="shareRefresh"
                class="w-full px-3 py-1.5 bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#1f283d] rounded-lg text-xs text-slate-800 dark:text-slate-200 focus:outline-hidden"
              >
                <option :value="5">5 Seconds (Ultra Realtime)</option>
                <option :value="10">10 Seconds (Recommended)</option>
                <option :value="15">15 Seconds</option>
                <option :value="30">30 Seconds</option>
                <option :value="60">60 Seconds</option>
              </select>
            </div>

            <div class="space-y-1">
              <label class="font-semibold text-slate-700 dark:text-slate-300">Default Color Theme</label>
              <select
                v-model="shareTheme"
                class="w-full px-3 py-1.5 bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#1f283d] rounded-lg text-xs text-slate-800 dark:text-slate-200 focus:outline-hidden"
              >
                <option value="auto">Auto (Match Client Theme)</option>
                <option value="dark">Dark Theme (Recommended)</option>
                <option value="light">Light Theme</option>
              </select>
            </div>
          </div>

          <!-- Include Auth Token Checkbox -->
          <div class="flex items-center gap-2 pt-1">
            <input
              id="includeTokenCheck"
              type="checkbox"
              v-model="shareIncludeToken"
              class="rounded text-blue-600 focus:ring-blue-500 w-4 h-4 cursor-pointer"
            />
            <label
              for="includeTokenCheck"
              class="text-slate-600 dark:text-slate-300 text-xs cursor-pointer select-none"
            >
              Include session auth token in URL (Enables seamless direct embedding in Slide Show / TV Kiosk displays)
            </label>
          </div>

          <!-- Step 4: Generated URL Box -->
          <div class="space-y-1.5 pt-2 border-t border-slate-100 dark:border-[#1b2234]">
            <label class="font-bold text-slate-700 dark:text-slate-200">3. Generated Shared Embed URL</label>
            <div class="flex items-center gap-2">
              <input
                readonly
                :value="generatedEmbedUrl"
                class="flex-1 px-3 py-2 bg-slate-100 dark:bg-[#0c101a] border border-slate-200 dark:border-[#1f283d] rounded-lg text-[11px] font-mono text-slate-700 dark:text-slate-300 select-all focus:outline-hidden"
              />
              <button
                type="button"
                @click="copyEmbedUrl"
                class="px-3 py-2 bg-slate-800 hover:bg-slate-700 text-white rounded-lg text-xs font-semibold flex items-center gap-1.5 transition cursor-pointer shrink-0"
              >
                <Check v-if="copySuccess" class="w-3.5 h-3.5 text-emerald-400" />
                <Copy v-else class="w-3.5 h-3.5" />
                <span>{{ copySuccess ? 'Copied!' : 'Copy URL' }}</span>
              </button>
              <button
                type="button"
                @click="openEmbedPreview"
                class="px-3 py-2 bg-white dark:bg-[#161c2d] border border-slate-200 dark:border-[#1f283d] hover:bg-slate-50 dark:hover:bg-[#1f283d] text-slate-700 dark:text-slate-200 rounded-lg text-xs font-semibold flex items-center gap-1.5 transition cursor-pointer shrink-0"
                title="Open in new window to preview"
              >
                <ExternalLink class="w-3.5 h-3.5" />
                <span>Preview</span>
              </button>
            </div>
          </div>
        </div>

        <!-- Modal Action Footer -->
        <div class="flex items-center justify-between pt-3 border-t border-slate-100 dark:border-[#1b2234]">
          <div class="text-[11px] text-slate-400">
            Paste this URL directly into <strong class="text-slate-300">Slide Show</strong> or use the quick action
            button.
          </div>
          <div class="flex items-center gap-2">
            <button
              type="button"
              @click="showEmbedModal = false"
              class="px-3.5 py-1.5 text-xs text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white cursor-pointer"
            >
              Close
            </button>
            <button
              type="button"
              @click="addEmbedToSlideShow"
              :disabled="addingToSlideShow"
              class="px-4 py-1.5 bg-blue-600 hover:bg-blue-500 text-white rounded-lg text-xs font-bold transition shadow-xs cursor-pointer flex items-center gap-1.5 disabled:opacity-50"
            >
              <Plus class="w-3.5 h-3.5" />
              <span>{{ addingToSlideShow ? 'Adding...' : '+ Add to Slide Show' }}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

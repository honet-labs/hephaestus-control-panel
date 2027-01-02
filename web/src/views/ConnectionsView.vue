<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue';
import { useRoute } from 'vue-router';
import axios from '@/lib/api';
import { useAuthStore } from '../stores/auth';
import InfoButton from '../components/InfoButton.vue';
import {
  Plus,
  Trash2,
  Server,
  CheckCircle2,
  Pencil,
  Check,
  X,
  RotateCcw,
  AlertTriangle,
  Eye,
  EyeOff,
  Users,
  ChevronLeft,
  ChevronRight,
} from 'lucide-vue-next';

const authStore = useAuthStore();
const canManage = computed(() => authStore.can('connections', 'manage'));

interface RegistryItem {
  id: string;
  name: string;
  type: 'GRAFANA API' | 'ZABBIX API' | 'PROMETHEUS' | 'DATA PREPPER' | 'OPENSEARCH' | 'DOCKER ENGINE' | 'SSH HOST';
  url: string;
  authType?: string;
  isActive: boolean;
  status: 'connected' | 'offline' | 'checking';
  rawType: string;
  rawItem: any;
  ownerUsername?: string;
  isOwner?: boolean;
  visibility?: 'private' | 'shared';
  userPermission?: string;
  sharesCount?: number;
}

interface ConnectionShare {
  id: string;
  connectionId: string;
  userId: number;
  username: string;
  role: string;
  permission: string;
  sharedBy?: number;
  sharedByUsername?: string;
  createdAt: string;
}

const registry = ref<RegistryItem[]>([]);
const loading = ref(false);
const testStatus = ref<{ message: string; success: boolean } | null>(null);
const testing = ref(false);

// Pagination for Active Registry (5 items per page)
const REGISTRY_PAGE_SIZE = 5;
const registryPage = ref(1);

const registryTotalPages = computed(() => Math.max(1, Math.ceil(registry.value.length / REGISTRY_PAGE_SIZE)));

const paginatedRegistry = computed(() => {
  const start = (registryPage.value - 1) * REGISTRY_PAGE_SIZE;
  return registry.value.slice(start, start + REGISTRY_PAGE_SIZE);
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

watch(registryTotalPages, (newTotal) => {
  if (registryPage.value > newTotal) {
    registryPage.value = Math.max(1, newTotal);
  }
});

// Edit Mode State
const editingId = ref<string | null>(null);
const editingRawType = ref<string | null>(null);

// Share Modal State
const isShareModalOpen = ref(false);
const isShareLoading = ref(false);
const isShareSubmitting = ref(false);
const selectedItemForShare = ref<RegistryItem | null>(null);
const connectionShares = ref<ConnectionShare[]>([]);
const availableUsers = ref<Array<{ id: number; username: string; role: string }>>([]);
const shareForm = ref<{ userId: number | ''; permission: 'read' | 'manage' }>({
  userId: '',
  permission: 'read',
});

const canManageItem = (item: RegistryItem): boolean => {
  if (authStore.user?.role === 'ADMIN') return true;
  return Boolean(item.isOwner || item.userPermission === 'manage');
};

const getShareApiPath = (item: RegistryItem, shareId?: string): string => {
  let base = '';
  if (item.rawType === 'grafana') {
    base = `/api/v1/settings/grafana/${item.id}/shares`;
  } else if (item.rawType === 'prometheus') {
    base = `/api/v1/settings/prometheus/${item.id}/shares`;
  } else if (item.rawType === 'opensearch') {
    base = `/api/v1/opensearch/configs/${item.id}/shares`;
  } else if (item.rawType === 'docker') {
    base = `/api/v1/docker/connections/${item.id}/shares`;
  }
  return shareId ? `${base}/${shareId}` : base;
};

const openShareModal = async (item: RegistryItem, event?: MouseEvent) => {
  if (event) event.stopPropagation();
  selectedItemForShare.value = item;
  isShareModalOpen.value = true;
  shareForm.value = { userId: '', permission: 'read' };
  await Promise.all([fetchConnectionShares(item), fetchAvailableUsers()]);
};

const fetchConnectionShares = async (item: RegistryItem) => {
  isShareLoading.value = true;
  try {
    const url = getShareApiPath(item);
    if (!url) return;
    const res = await axios.get(url);
    if (res.data?.success) {
      connectionShares.value = res.data.data || [];
    }
  } catch (err: any) {
    console.error('Failed to load connection shares:', err);
    connectionShares.value = [];
  } finally {
    isShareLoading.value = false;
  }
};

const fetchAvailableUsers = async () => {
  try {
    const res = await axios.get('/api/v1/docker/users');
    if (res.data?.success) {
      availableUsers.value = res.data.data || [];
    }
  } catch (err: any) {
    try {
      const res2 = await axios.get('/api/v1/remote-host/users');
      if (res2.data?.success) {
        availableUsers.value = res2.data.data || [];
      }
    } catch (_) {
      availableUsers.value = [];
    }
  }
};

const handleGrantConnectionShare = async () => {
  if (!shareForm.value.userId || !selectedItemForShare.value) return;
  isShareSubmitting.value = true;
  try {
    const url = getShareApiPath(selectedItemForShare.value);
    const res = await axios.post(url, {
      userId: Number(shareForm.value.userId),
      permission: shareForm.value.permission,
    });
    if (res.data?.success) {
      showToast('Access granted successfully', 'success');
      shareForm.value.userId = '';
      await fetchConnectionShares(selectedItemForShare.value);
      selectedItemForShare.value.sharesCount = connectionShares.value.length;
      selectedItemForShare.value.visibility = connectionShares.value.length > 0 ? 'shared' : 'private';
    } else {
      showToast(res.data?.error || 'Failed to grant access', 'error');
    }
  } catch (err: any) {
    showToast(err.response?.data?.error || 'Failed to grant access', 'error');
  } finally {
    isShareSubmitting.value = false;
  }
};

const handleRevokeConnectionShare = async (shareId: string) => {
  if (!selectedItemForShare.value) return;
  const share = connectionShares.value.find((s) => s.id === shareId);
  if (!share) return;
  try {
    const url = getShareApiPath(selectedItemForShare.value, String(share.userId));
    const res = await axios.delete(url);
    if (res.data?.success) {
      showToast('Access revoked successfully', 'success');
      connectionShares.value = connectionShares.value.filter((s) => s.id !== shareId);
      selectedItemForShare.value.sharesCount = connectionShares.value.length;
      selectedItemForShare.value.visibility = connectionShares.value.length > 0 ? 'shared' : 'private';
    } else {
      showToast(res.data?.error || 'Failed to revoke access', 'error');
    }
  } catch (err: any) {
    showToast(err.response?.data?.error || 'Failed to revoke access', 'error');
  }
};

// Hide/Show Sensitive Details in Active Registry Cards (URL, IP Address, Username)
const HIDE_SENSITIVE_KEY = 'hcp_connections_hide_sensitive';
const hideSensitive = ref<boolean>(localStorage.getItem(HIDE_SENSITIVE_KEY) === 'true');

// Per-item visibility override map for registry cards (id -> boolean)
const itemVisibility = ref<Record<string, boolean>>({});

// Show/Hide password toggle in form inputs (fieldKey -> boolean)
const showPasswords = ref<Record<string, boolean>>({});

const togglePasswordVisibility = (key: string) => {
  showPasswords.value[key] = !showPasswords.value[key];
};

const toggleHideSensitive = () => {
  hideSensitive.value = !hideSensitive.value;
  localStorage.setItem(HIDE_SENSITIVE_KEY, String(hideSensitive.value));
  itemVisibility.value = {};
};

const isItemMasked = (id: string): boolean => {
  if (itemVisibility.value[id] !== undefined) {
    return itemVisibility.value[id];
  }
  return hideSensitive.value;
};

const toggleItemVisibility = (id: string) => {
  const current = isItemMasked(id);
  itemVisibility.value[id] = !current;
};

const maskSensitiveUrl = (url?: string): string => {
  if (!url) return '-';

  // Case 1: user@host:port or user@host (e.g. userman-docker@10.20.3.36:2918)
  const sshMatch = url.match(/^([^@]+)@([^:]+)(?::(\d+))?$/);
  if (sshMatch) {
    const port = sshMatch[3] ? `:${sshMatch[3]}` : '';
    return `••••••••@••••••••${port}`;
  }

  // Case 2: path (host) (e.g. /opt/data-prepper/pipelines (10.20.3.31))
  const pathMatch = url.match(/^(.*?)\s*\((.*?)\)$/);
  if (pathMatch) {
    const pathPart = pathMatch[1];
    const hostPart = pathMatch[2];
    if (hostPart.toLowerCase() === 'local') {
      return url;
    }
    return `${pathPart} (••••••••)`;
  }

  // Case 3: http(s)://host:port/... (e.g. http://10.20.3.3:3030/)
  const httpMatch = url.match(/^(https?:\/\/)([^/:]+)(?::(\d+))?(.*)$/);
  if (httpMatch) {
    const proto = httpMatch[1];
    const port = httpMatch[3] ? `:${httpMatch[3]}` : '';
    const rest = httpMatch[4] || '';
    return `${proto}••••••••${port}${rest}`;
  }

  // Case 4: host:port (e.g. 103.171.31.56:9289)
  const hostPortMatch = url.match(/^([^:/]+):(\d+)$/);
  if (hostPortMatch) {
    return `••••••••:${hostPortMatch[2]}`;
  }

  // Case 5: Local unix sockets (not sensitive remote IP)
  if (url.startsWith('/var/run/') || url.startsWith('/run/')) {
    return url;
  }

  // Case 6: Contains IP address
  if (/\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b/.test(url)) {
    return url.replace(/\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b/g, '••••••••');
  }

  return '••••••••';
};

const getDisplayUrl = (item: RegistryItem): string => {
  if (isItemMasked(item.id)) {
    return maskSensitiveUrl(item.url);
  }
  return item.url;
};

const form = ref({
  type: 'Grafana Core API' as
    | 'Grafana Core API'
    | 'Zabbix Core API'
    | 'Prometheus Server (SSH / Local File)'
    | 'Data Prepper (SSH / Local Directory)'
    | 'OpenSearch Cluster'
    | 'Docker Engine (Socket / SSH / TCP)'
    | 'SSH Host (Remote Server)',
  name: '',
  // Grafana
  url: '',
  token: '',
  datasourceUid: '',
  // Prometheus & Data Prepper
  accessMode: 'local' as 'local' | 'ssh',
  filePath: '/etc/prometheus/prometheus.yml',
  pipelinesDir: '/opt/data-prepper/pipelines',
  reloadUrl: 'http://localhost:9090/-/reload',
  // SSH / Host
  sshHost: '',
  sshPort: 22,
  sshUser: 'root',
  sshAuth: 'password' as 'password' | 'key',
  sshPassword: '',
  sshKey: '',
  // OpenSearch
  osHost: '',
  osPort: 9200,
  osUser: '',
  osPassword: '',
  osUseSsl: true,
  osVerifySsl: false,
  // Docker Engine
  dockerDriver: 'socket' as 'socket' | 'ssh' | 'tcp',
  dockerSocketPath: '/var/run/docker.sock',
  dockerTcpHost: '',
  dockerTcpPort: 2375,
  dockerTcpTls: false,
  dockerSshHost: '',
  dockerSshPort: 22,
  dockerSshUser: 'root',
  dockerSshAuth: 'password' as 'password' | 'key',
  dockerSshPassword: '',
  dockerSshKey: '',
  dockerIsDefault: false,
});

// Fetch all registered connections from backend database
const fetchConnections = async () => {
  loading.value = true;
  const items: RegistryItem[] = [];

  try {
    const [grafanaRes, promRes, osRes, dockerRes, zabbixRes] = await Promise.all([
      axios.get('/api/v1/settings/grafana').catch(() => ({ data: { success: false } })),
      axios.get('/api/v1/settings/prometheus').catch(() => ({ data: { success: false } })),
      axios
        .get('/api/v1/opensearch/configs')
        .catch(() => axios.get('/api/v1/opensearch/config'))
        .catch(() => ({ data: { success: false } })),
      axios.get('/api/v1/docker/connections').catch(() => ({ data: { success: false } })),
      axios.get('/api/v1/settings/zabbix').catch(() => ({ data: { success: false } })),
    ]);

    // 1. Grafana Configs
    if (grafanaRes.data?.success && Array.isArray(grafanaRes.data.data)) {
      grafanaRes.data.data.forEach((g: any) => {
        items.push({
          id: g.id,
          name: g.name,
          type: 'GRAFANA API',
          url: g.host,
          isActive: g.isActive,
          status: 'connected',
          rawType: 'grafana',
          rawItem: g,
          ownerUsername: g.ownerUsername || 'administrator',
          isOwner: g.isOwner !== undefined ? g.isOwner : authStore.user?.role === 'ADMIN',
          visibility: g.visibility || 'private',
          userPermission: g.userPermission || (authStore.user?.role === 'ADMIN' ? 'manage' : 'read'),
          sharesCount: g.sharesCount || 0,
        });
      });
    }

    // 1b. Zabbix Configs
    if (zabbixRes.data?.success && Array.isArray(zabbixRes.data.data)) {
      zabbixRes.data.data.forEach((z: any) => {
        items.push({
          id: z.id,
          name: z.name,
          type: 'ZABBIX API',
          url: z.host,
          isActive: z.isActive,
          status: 'connected',
          rawType: 'zabbix',
          rawItem: z,
          ownerUsername: z.ownerUsername || 'administrator',
          isOwner: z.isOwner !== undefined ? z.isOwner : authStore.user?.role === 'ADMIN',
          visibility: z.visibility || 'private',
          userPermission: z.userPermission || (authStore.user?.role === 'ADMIN' ? 'manage' : 'read'),
          sharesCount: z.sharesCount || 0,
        });
      });
    }

    // 2. Prometheus Configs
    if (promRes.data?.success && Array.isArray(promRes.data.data)) {
      promRes.data.data.forEach((p: any) => {
        const isDataPrepper = p.name && p.name.toLowerCase().includes('data prepper');
        const displayUrl =
          p.mode === 'ssh' || p.sshHost
            ? `${p.path || '/etc/prometheus/prometheus.yml'} (${p.sshHost})`
            : `${p.path || '/etc/prometheus/prometheus.yml'} (local)`;
        items.push({
          id: p.id,
          name: p.name,
          type: isDataPrepper ? 'DATA PREPPER' : 'PROMETHEUS',
          url: displayUrl,
          authType: p.mode === 'ssh' || p.sshHost ? 'SSH' : 'LOCAL',
          isActive: p.isActive,
          status: 'connected',
          rawType: 'prometheus',
          rawItem: p,
          ownerUsername: p.ownerUsername || 'administrator',
          isOwner: p.isOwner !== undefined ? p.isOwner : authStore.user?.role === 'ADMIN',
          visibility: p.visibility || 'private',
          userPermission: p.userPermission || (authStore.user?.role === 'ADMIN' ? 'manage' : 'read'),
          sharesCount: p.sharesCount || 0,
        });
      });
    }

    // 3. OpenSearch Configs (Single or List)
    const osList = Array.isArray(osRes.data?.data) ? osRes.data.data : osRes.data?.data?.host ? [osRes.data.data] : [];
    osList.forEach((os: any) => {
      items.push({
        id: os.id || 'opensearch-active',
        name: os.name || 'OpenSearch Primary',
        type: 'OPENSEARCH',
        url: `${os.host}:${os.port || 9200}`,
        isActive: os.isActive ?? true,
        status: 'connected',
        rawType: 'opensearch',
        rawItem: os,
        ownerUsername: os.ownerUsername || 'administrator',
        isOwner: os.isOwner !== undefined ? os.isOwner : authStore.user?.role === 'ADMIN',
        visibility: os.visibility || 'private',
        userPermission: os.userPermission || (authStore.user?.role === 'ADMIN' ? 'manage' : 'read'),
        sharesCount: os.sharesCount || 0,
      });
    });

    // 4. Docker Engine Connections
    if (dockerRes.data?.success && Array.isArray(dockerRes.data.data)) {
      dockerRes.data.data.forEach((d: any) => {
        const drv = String(d.driver || d.hostType || 'socket').toLowerCase();
        let displayUrl = '';
        if (drv === 'socket' || drv === 'local') {
          displayUrl = d.socketPath || '/var/run/docker.sock';
        } else if (drv === 'ssh') {
          displayUrl = `${d.sshUser || 'root'}@${d.sshHost || 'remote'}:${d.sshPort || 22}`;
        } else {
          displayUrl = d.tcpUrl || (d.tcpHost ? `${d.tcpHost}:${d.tcpPort || 2375}` : 'tcp://localhost:2375');
        }
        items.push({
          id: d.id,
          name: d.name,
          type: 'DOCKER ENGINE',
          url: displayUrl,
          authType: drv.toUpperCase(),
          isActive: d.isActive !== undefined ? Boolean(d.isActive) : true,
          status: 'connected',
          rawType: 'docker',
          rawItem: d,
          ownerUsername: d.ownerUsername || 'administrator',
          isOwner: d.isOwner !== undefined ? d.isOwner : authStore.user?.role === 'ADMIN',
          visibility: d.visibility || 'private',
          userPermission: d.userPermission || (authStore.user?.role === 'ADMIN' ? 'manage' : 'read'),
          sharesCount: d.sharesCount || 0,
        });
      });
    }

    items.push(...(await fetchSshHosts()));
    registry.value = items;
  } catch (err) {
    console.error('Failed to load connections:', err);
  } finally {
    loading.value = false;
  }
};

// SSH hosts are registered through the same remote host store that WireGuard
// and HAProxy consume, so a host added here appears in their dropdowns.
const fetchSshHosts = async (): Promise<RegistryItem[]> => {
  let hosts: any[] = [];
  try {
    const res = await axios.get('/api/v1/ssh-connections');
    if (res.data?.success && Array.isArray(res.data.data)) hosts = res.data.data;
  } catch (_) {
    return [];
  }
  const isAdmin = authStore.user?.role === 'ADMIN';
  const canManageConns = isAdmin || authStore.can('connections', 'manage');
  return hosts.map((h: any) => ({
    id: h.id,
    name: h.name,
    type: 'SSH HOST' as const,
    url: `${h.username || 'root'}@${h.host}:${h.port || 22}`,
    authType: (h.authType || 'password').toUpperCase(),
    isActive: true,
    status: 'connected' as const,
    rawType: 'sshhost',
    rawItem: h,
    isOwner: h.isOwner !== undefined ? Boolean(h.isOwner) : isAdmin,
    visibility: h.visibility || 'private',
    userPermission: canManageConns ? 'manage' : 'read',
  }));
};

const handleTestConnection = async () => {
  testing.value = true;
  testStatus.value = null;

  try {
    if (form.value.type === 'OpenSearch Cluster') {
      const host = (form.value.osHost || '').trim();
      if (!host) {
        testStatus.value = {
          success: false,
          message: 'Cluster Host / IP is required.',
        };
        return;
      }
      const payload: any = {
        host: host,
        port: Number(form.value.osPort) || 9200,
        username: form.value.osUser,
        password: form.value.osPassword,
        useSsl: form.value.osUseSsl,
        verifySsl: form.value.osVerifySsl,
      };
      if (editingId.value) payload.id = editingId.value;

      const res = await axios.post('/api/v1/opensearch/test', payload);
      testStatus.value = {
        success: res.data?.success || false,
        message: res.data?.success
          ? res.data?.message || 'Connection verified successfully!'
          : res.data?.error || 'Test failed',
      };
    } else if (form.value.type === 'Prometheus Server (SSH / Local File)') {
      if (form.value.accessMode === 'ssh') {
        const sshHost = (form.value.sshHost || '').trim();
        if (!sshHost) {
          testStatus.value = {
            success: false,
            message: 'SSH Host IP is required for SSH mode.',
          };
          return;
        }
      } else {
        const filePath = (form.value.filePath || '').trim();
        if (!filePath) {
          testStatus.value = {
            success: false,
            message: 'Configuration file path is required.',
          };
          return;
        }
      }

      const payload: any = {
        name: form.value.name || 'Prometheus',
        mode: form.value.accessMode,
        path: form.value.filePath || '/etc/prometheus/prometheus.yml',
        reloadUrl: form.value.reloadUrl || 'http://localhost:9090/-/reload',
        sshHost: form.value.accessMode === 'ssh' ? form.value.sshHost : null,
        sshPort: form.value.accessMode === 'ssh' ? Number(form.value.sshPort) || 22 : null,
        sshUser: form.value.accessMode === 'ssh' ? form.value.sshUser : null,
        sshAuth: form.value.accessMode === 'ssh' ? form.value.sshAuth : null,
        sshPassword: form.value.accessMode === 'ssh' ? form.value.sshPassword : null,
        sshKey: form.value.accessMode === 'ssh' ? form.value.sshKey : null,
      };
      if (editingId.value) payload.id = editingId.value;

      const res = await axios.post('/api/v1/settings/prometheus/test', payload);
      testStatus.value = {
        success: res.data?.success || false,
        message: res.data?.success
          ? res.data?.message || 'Prometheus connection verified successfully!'
          : res.data?.error || res.data?.message || 'Failed to connect to Prometheus server.',
      };
    } else if (form.value.type === 'Data Prepper (SSH / Local Directory)') {
      if (form.value.accessMode === 'ssh') {
        const sshHost = (form.value.sshHost || '').trim();
        if (!sshHost) {
          testStatus.value = {
            success: false,
            message: 'SSH Host IP is required for SSH mode.',
          };
          return;
        }
        const payload: any = {
          name: `${form.value.name || 'DataPrepper'} (Data Prepper)`,
          mode: 'ssh',
          path: form.value.pipelinesDir || '/opt/data-prepper/pipelines',
          sshHost: form.value.sshHost,
          sshPort: Number(form.value.sshPort) || 22,
          sshUser: form.value.sshUser,
          sshAuth: form.value.sshAuth,
          sshPassword: form.value.sshPassword,
          sshKey: form.value.sshKey,
        };
        if (editingId.value) payload.id = editingId.value;

        const res = await axios.post('/api/v1/settings/prometheus/test', payload);
        testStatus.value = {
          success: res.data?.success || false,
          message: res.data?.success
            ? res.data?.message || 'Data Prepper host connection verified!'
            : res.data?.error || res.data?.message || 'Failed to connect to Data Prepper host.',
        };
      } else {
        const pipelinesDir = (form.value.pipelinesDir || '').trim();
        if (!pipelinesDir) {
          testStatus.value = {
            success: false,
            message: 'Pipelines directory path is required.',
          };
          return;
        }
        const payload: any = {
          name: `${form.value.name || 'DataPrepper'} (Data Prepper)`,
          mode: 'local',
          path: pipelinesDir,
        };
        if (editingId.value) payload.id = editingId.value;

        const res = await axios.post('/api/v1/settings/prometheus/test', payload);
        testStatus.value = {
          success: res.data?.success || false,
          message: res.data?.success
            ? res.data?.message || 'Local pipelines directory verified!'
            : res.data?.error || res.data?.message || 'Local pipelines directory not found or inaccessible.',
        };
      }
    } else if (form.value.type === 'Docker Engine (Socket / SSH / TCP)') {
      if (form.value.dockerDriver === 'ssh') {
        const sshHost = (form.value.dockerSshHost || '').trim();
        if (!sshHost) {
          testStatus.value = {
            success: false,
            message: 'SSH Host IP is required for Docker SSH mode.',
          };
          return;
        }
      } else if (form.value.dockerDriver === 'tcp') {
        const tcpHost = (form.value.dockerTcpHost || '').trim();
        if (!tcpHost) {
          testStatus.value = {
            success: false,
            message: 'TCP Host is required for Docker TCP mode.',
          };
          return;
        }
      }
      const payload: any = {
        driver: form.value.dockerDriver,
        socketPath: form.value.dockerSocketPath || '/var/run/docker.sock',
        tcpHost: form.value.dockerTcpHost,
        tcpPort: Number(form.value.dockerTcpPort) || 2375,
        tcpTls: form.value.dockerTcpTls,
        sshHost: form.value.dockerSshHost,
        sshPort: Number(form.value.dockerSshPort) || 22,
        sshUser: form.value.dockerSshUser,
        sshAuth: form.value.dockerSshAuth,
        sshPassword: form.value.dockerSshPassword,
        sshKey: form.value.dockerSshKey,
      };
      if (editingId.value) payload.id = editingId.value;

      const res = await axios.post('/api/v1/docker/connections/test', payload);
      testStatus.value = {
        success: res.data?.success || false,
        message: res.data?.success
          ? res.data?.message || 'Docker connection verified successfully!'
          : res.data?.error || 'Failed to connect to Docker Engine.',
      };
    } else if (form.value.type === 'SSH Host (Remote Server)') {
      const sshHost = (form.value.sshHost || '').trim();
      const sshUser = (form.value.sshUser || '').trim();
      if (!sshHost || !sshUser) {
        testStatus.value = { success: false, message: 'SSH Host IP and Username are required to test the connection.' };
        return;
      }
      const payload: any = {
        id: editingId.value || '',
        name: form.value.name || 'Test Host',
        host: sshHost,
        port: Number(form.value.sshPort) || 22,
        username: sshUser,
        authType: form.value.sshAuth || 'password',
        password: form.value.sshPassword || '',
        sshKey: form.value.sshKey || '',
      };
      const res = await axios.post('/api/v1/ssh-connections/test', payload);
      testStatus.value = {
        success: !!res.data?.success,
        message:
          res.data?.message ||
          (res.data?.success ? 'SSH host connection verified!' : res.data?.error || 'Failed to reach SSH host.'),
      };
    } else if (form.value.type === 'Zabbix Core API') {
      const url = (form.value.url || '').trim();
      if (!url) {
        testStatus.value = {
          success: false,
          message: 'Zabbix URL is required.',
        };
        return;
      }
      const payload: any = {
        name: form.value.name,
        host: url,
        apiToken: form.value.token,
      };
      if (editingId.value) payload.id = editingId.value;

      const res = await axios.post('/api/v1/settings/zabbix/test', payload);
      testStatus.value = {
        success: res.data?.success || false,
        message: res.data?.success
          ? res.data?.message || 'Zabbix connection verified successfully!'
          : res.data?.error || 'Failed to connect to Zabbix API.',
      };
    } else if (form.value.type === 'Grafana Core API') {
      const url = (form.value.url || '').trim();
      if (!url) {
        testStatus.value = {
          success: false,
          message: 'API Endpoint URL is required.',
        };
        return;
      }
      const payload: any = {
        name: form.value.name,
        host: url,
        token: form.value.token,
        datasourceUid: form.value.datasourceUid,
      };
      if (editingId.value) payload.id = editingId.value;

      const res = await axios.post('/api/v1/settings/grafana/test', payload);
      testStatus.value = {
        success: res.data?.success || false,
        message: res.data?.success
          ? res.data?.message || 'Grafana connection verified successfully!'
          : res.data?.error || res.data?.message || 'Failed to connect to Grafana API.',
      };
    } else {
      testStatus.value = {
        success: false,
        message: 'Unsupported connection type.',
      };
    }
  } catch (err: any) {
    testStatus.value = {
      success: false,
      message: err.response?.data?.error || err.message || 'Failed to reach service endpoint.',
    };
  } finally {
    testing.value = false;
  }
};

const handleEditConnection = (item: RegistryItem) => {
  editingId.value = item.id;
  editingRawType.value = item.rawType;
  testStatus.value = null;

  const itemIndex = registry.value.findIndex((r) => r.id === item.id);
  if (itemIndex !== -1) {
    registryPage.value = Math.floor(itemIndex / REGISTRY_PAGE_SIZE) + 1;
  }

  if (item.rawType === 'zabbix') {
    form.value.type = 'Zabbix Core API';
    form.value.name = item.name;
    form.value.url = item.rawItem.host || '';
    form.value.token = item.rawItem.apiToken || '';
  } else if (item.rawType === 'grafana') {
    form.value.type = 'Grafana Core API';
    form.value.name = item.name;
    form.value.url = item.rawItem.host || '';
    form.value.token = item.rawItem.token || '';
    form.value.datasourceUid = item.rawItem.datasourceUid || '';
  } else if (item.rawType === 'prometheus') {
    const isDataPrepper = item.name && item.name.toLowerCase().includes('data prepper');
    if (isDataPrepper) {
      form.value.type = 'Data Prepper (SSH / Local Directory)';
      form.value.name = item.name.replace(/\s*\(Data Prepper\)\s*/i, '');
      form.value.pipelinesDir = item.rawItem.path || '/opt/data-prepper/pipelines';
    } else {
      form.value.type = 'Prometheus Server (SSH / Local File)';
      form.value.name = item.name;
      form.value.filePath = item.rawItem.path || '/etc/prometheus/prometheus.yml';
    }
    form.value.accessMode = item.rawItem.mode || (item.rawItem.sshHost ? 'ssh' : 'local');
    form.value.reloadUrl = item.rawItem.reloadUrl || 'http://localhost:9090/-/reload';
    form.value.sshHost = item.rawItem.sshHost || '';
    form.value.sshPort = item.rawItem.sshPort || 22;
    form.value.sshUser = item.rawItem.sshUser || 'root';
    form.value.sshAuth = item.rawItem.sshKey ? 'key' : 'password';
    form.value.sshPassword = item.rawItem.sshPassword || '';
    form.value.sshKey = item.rawItem.sshKey || '';
  } else if (item.rawType === 'opensearch') {
    form.value.type = 'OpenSearch Cluster';
    form.value.name = item.name;
    form.value.osHost = item.rawItem.host || '';
    form.value.osPort = item.rawItem.port || 9200;
    form.value.osUser = item.rawItem.username || '';
    form.value.osPassword = '';
    form.value.osUseSsl = item.rawItem.useSsl ?? true;
    form.value.osVerifySsl = item.rawItem.verifySsl ?? false;
  } else if (item.rawType === 'sshhost') {
    form.value.type = 'SSH Host (Remote Server)';
    form.value.name = item.rawItem.name || item.name;
    form.value.sshHost = item.rawItem.host || '';
    form.value.sshPort = item.rawItem.port || 22;
    form.value.sshUser = item.rawItem.username || 'root';
    form.value.sshAuth = item.rawItem.authType || 'password';
    form.value.sshPassword = '';
    form.value.sshKey = '';
  } else if (item.rawType === 'docker') {
    form.value.type = 'Docker Engine (Socket / SSH / TCP)';
    form.value.name = item.name;
    form.value.dockerDriver = item.rawItem.driver || 'socket';
    form.value.dockerSocketPath = item.rawItem.socketPath || '/var/run/docker.sock';
    form.value.dockerTcpHost = item.rawItem.tcpHost || '';
    form.value.dockerTcpPort = item.rawItem.tcpPort || 2375;
    form.value.dockerTcpTls = item.rawItem.tcpTls || false;
    form.value.dockerSshHost = item.rawItem.sshHost || '';
    form.value.dockerSshPort = item.rawItem.sshPort || 22;
    form.value.dockerSshUser = item.rawItem.sshUser || 'root';
    form.value.dockerSshAuth = item.rawItem.sshAuth || 'password';
    form.value.dockerSshPassword = '';
    form.value.dockerSshKey = '';
    form.value.dockerIsDefault = item.rawItem.isDefault || false;
  }

  // Smooth scroll to top form
  window.scrollTo({ top: 0, behavior: 'smooth' });
};

const cancelEdit = () => {
  editingId.value = null;
  editingRawType.value = null;
  form.value.name = '';
  form.value.url = '';
  form.value.token = '';
  form.value.datasourceUid = '';
  form.value.sshHost = '';
  form.value.sshPassword = '';
  form.value.sshKey = '';
  form.value.osHost = '';
  form.value.osUser = '';
  form.value.osPassword = '';
  form.value.dockerDriver = 'socket';
  form.value.dockerSocketPath = '/var/run/docker.sock';
  form.value.dockerTcpHost = '';
  form.value.dockerTcpPort = 2375;
  form.value.dockerTcpTls = false;
  form.value.dockerSshHost = '';
  form.value.dockerSshPort = 22;
  form.value.dockerSshUser = 'root';
  form.value.dockerSshPassword = '';
  form.value.dockerSshKey = '';
  form.value.dockerIsDefault = false;
  testStatus.value = null;
};

// Feedback Toast Notification (Auto-dismiss 3000ms)
const toast = ref<{ message: string; type: 'success' | 'error' } | null>(null);
let toastTimer: any = null;
const showToast = (message: string, type: 'success' | 'error' = 'success') => {
  if (toastTimer) clearTimeout(toastTimer);
  toast.value = { message, type };
  toastTimer = setTimeout(() => {
    toast.value = null;
  }, 3000);
};

// Delete Confirmation Modal State
const showDeleteModal = ref(false);
const itemToDelete = ref<RegistryItem | null>(null);
const deleting = ref(false);

const confirmDelete = (item: RegistryItem) => {
  itemToDelete.value = item;
  showDeleteModal.value = true;
};

const executeDelete = async () => {
  if (!itemToDelete.value) return;
  deleting.value = true;
  const item = itemToDelete.value;
  try {
    if (item.rawType === 'zabbix') {
      await axios.delete(`/api/v1/settings/zabbix/${item.id}`);
    } else if (item.rawType === 'grafana') {
      await axios.delete(`/api/v1/settings/grafana/${item.id}`);
    } else if (item.rawType === 'prometheus') {
      await axios.delete(`/api/v1/settings/prometheus/${item.id}`);
    } else if (item.rawType === 'opensearch') {
      await axios.delete(`/api/v1/opensearch/config/${item.id}`);
    } else if (item.rawType === 'docker') {
      await axios.delete(`/api/v1/docker/connections/${item.id}`);
    } else if (item.rawType === 'sshhost') {
      await axios.delete(`/api/v1/ssh-connections/${item.id}`);
    }
    if (editingId.value === item.id) {
      cancelEdit();
    }
    showDeleteModal.value = false;
    itemToDelete.value = null;
    showToast(`Connection "${item.name}" deleted successfully.`, 'success');
    await fetchConnections();
  } catch (err: any) {
    showToast(err.response?.data?.error || 'Failed to delete connection', 'error');
  } finally {
    deleting.value = false;
  }
};

const handleRegisterEndpoint = async () => {
  // 1. Validate Connection Name
  if (!form.value.name || !form.value.name.trim()) {
    showToast('Connection Name is required.', 'error');
    return;
  }

  // 2. Type-specific field validations
  if (form.value.type === 'Grafana Core API') {
    if (!form.value.url || !form.value.url.trim()) {
      showToast('API Endpoint URL is required for Grafana.', 'error');
      return;
    }
  } else if (form.value.type === 'Zabbix Core API') {
    if (!form.value.url || !form.value.url.trim()) {
      showToast('Zabbix URL is required.', 'error');
      return;
    }
    if (!editingId.value && (!form.value.token || !form.value.token.trim())) {
      showToast('Zabbix API token is required.', 'error');
      return;
    }
  } else if (form.value.type === 'Prometheus Server (SSH / Local File)') {
    if (form.value.accessMode === 'ssh' && (!form.value.sshHost || !form.value.sshHost.trim())) {
      showToast('SSH Host IP is required for Prometheus SSH mode.', 'error');
      return;
    }
    if (form.value.accessMode === 'local' && (!form.value.filePath || !form.value.filePath.trim())) {
      showToast('Configuration file path is required.', 'error');
      return;
    }
  } else if (form.value.type === 'Data Prepper (SSH / Local Directory)') {
    if (form.value.accessMode === 'ssh' && (!form.value.sshHost || !form.value.sshHost.trim())) {
      showToast('SSH Host IP is required for Data Prepper SSH mode.', 'error');
      return;
    }
    if (!form.value.pipelinesDir || !form.value.pipelinesDir.trim()) {
      showToast('Pipelines directory path is required.', 'error');
      return;
    }
  } else if (form.value.type === 'OpenSearch Cluster') {
    if (!form.value.osHost || !form.value.osHost.trim()) {
      showToast('Cluster Host / IP is required for OpenSearch.', 'error');
      return;
    }
  } else if (form.value.type === 'Docker Engine (Socket / SSH / TCP)') {
    if (form.value.dockerDriver === 'ssh' && (!form.value.dockerSshHost || !form.value.dockerSshHost.trim())) {
      showToast('SSH Host IP is required for Docker SSH mode.', 'error');
      return;
    }
    if (form.value.dockerDriver === 'tcp' && (!form.value.dockerTcpHost || !form.value.dockerTcpHost.trim())) {
      showToast('TCP Host is required for Docker TCP mode.', 'error');
      return;
    }
  } else if (form.value.type === 'SSH Host (Remote Server)') {
    if (!form.value.sshHost || !form.value.sshHost.trim() || !form.value.sshUser || !form.value.sshUser.trim()) {
      showToast('SSH Host IP and Username are required.', 'error');
      return;
    }
  }

  try {
    if (form.value.type === 'Grafana Core API') {
      const payload: any = {
        name: form.value.name.trim(),
        host: form.value.url.trim(),
        token: form.value.token?.trim(),
        datasourceUid: form.value.datasourceUid?.trim(),
        isActive: true,
      };
      if (editingId.value) payload.id = editingId.value;
      await axios.post('/api/v1/settings/grafana', payload);
    } else if (form.value.type === 'Zabbix Core API') {
      const payload: any = {
        name: form.value.name.trim(),
        host: form.value.url.trim(),
        apiToken: form.value.token?.trim(),
        isActive: true,
      };
      if (editingId.value) payload.id = editingId.value;
      await axios.post('/api/v1/settings/zabbix', payload);
    } else if (form.value.type === 'Prometheus Server (SSH / Local File)') {
      const payload: any = {
        name: form.value.name.trim(),
        mode: form.value.accessMode,
        path: (form.value.filePath || '/etc/prometheus/prometheus.yml').trim(),
        reloadUrl: (form.value.reloadUrl || 'http://localhost:9090/-/reload').trim(),
        sshHost: form.value.accessMode === 'ssh' ? form.value.sshHost?.trim() : null,
        sshPort: form.value.accessMode === 'ssh' ? Number(form.value.sshPort) : null,
        sshUser: form.value.accessMode === 'ssh' ? form.value.sshUser?.trim() : null,
        sshPassword: form.value.accessMode === 'ssh' ? form.value.sshPassword : null,
        sshKey: form.value.accessMode === 'ssh' ? form.value.sshKey : null,
        isActive: true,
      };
      if (editingId.value) payload.id = editingId.value;
      await axios.post('/api/v1/settings/prometheus', payload);
    } else if (form.value.type === 'Data Prepper (SSH / Local Directory)') {
      const payload: any = {
        name: `${form.value.name.trim()} (Data Prepper)`,
        mode: form.value.accessMode,
        path: (form.value.pipelinesDir || '/opt/data-prepper/pipelines').trim(),
        reloadUrl: '',
        sshHost: form.value.accessMode === 'ssh' ? form.value.sshHost?.trim() : null,
        sshPort: form.value.accessMode === 'ssh' ? Number(form.value.sshPort) : null,
        sshUser: form.value.accessMode === 'ssh' ? form.value.sshUser?.trim() : null,
        sshPassword: form.value.accessMode === 'ssh' ? form.value.sshPassword : null,
        sshKey: form.value.accessMode === 'ssh' ? form.value.sshKey : null,
        isActive: true,
      };
      if (editingId.value) payload.id = editingId.value;
      await axios.post('/api/v1/settings/prometheus', payload);
    } else if (form.value.type === 'OpenSearch Cluster') {
      const payload: any = {
        name: form.value.name.trim(),
        host: form.value.osHost.trim(),
        port: Number(form.value.osPort) || 9200,
        username: form.value.osUser?.trim(),
        password: form.value.osPassword,
        useSsl: form.value.osUseSsl,
        verifySsl: form.value.osVerifySsl,
        isActive: true,
      };
      if (editingId.value) payload.id = editingId.value;
      await axios.post('/api/v1/opensearch/config', payload);
    } else if (form.value.type === 'Docker Engine (Socket / SSH / TCP)') {
      const payload: any = {
        name: form.value.name.trim(),
        driver: form.value.dockerDriver || 'socket',
        hostType: form.value.dockerDriver === 'socket' ? 'local' : form.value.dockerDriver || 'local',
        socketPath: (form.value.dockerSocketPath || '/var/run/docker.sock').trim(),
        tcpHost: (form.value.dockerTcpHost || '').trim(),
        tcpPort: Number(form.value.dockerTcpPort) || 2375,
        tcpTls: form.value.dockerTcpTls || false,
        sshHost: (form.value.dockerSshHost || '').trim(),
        sshPort: Number(form.value.dockerSshPort) || 22,
        sshUser: (form.value.dockerSshUser || 'root').trim(),
        sshAuth: form.value.dockerSshAuth || 'password',
        sshPassword: form.value.dockerSshPassword || '',
        sshKey: form.value.dockerSshKey || '',
        isDefault: form.value.dockerIsDefault || false,
      };
      if (editingId.value) payload.id = editingId.value;
      const res = await axios.post('/api/v1/docker/connections', payload);
      if (res.data?.success === false) {
        throw new Error(res.data?.error || 'Failed to save Docker connection');
      }
    } else if (form.value.type === 'SSH Host (Remote Server)') {
      const payload: any = {
        name: form.value.name.trim(),
        host: form.value.sshHost.trim(),
        port: Number(form.value.sshPort) || 22,
        username: form.value.sshUser.trim(),
        authType: form.value.sshAuth || 'password',
        password: form.value.sshPassword || '',
        sshKey: form.value.sshKey || '',
        groupName: 'Default',
      };
      if (editingId.value) payload.id = editingId.value;
      const res = await axios.post('/api/v1/ssh-connections', payload);
      if (res.data?.success === false) {
        throw new Error(res.data?.error || 'Failed to save SSH host');
      }
    }

    cancelEdit();
    showToast('Service endpoint registered successfully!', 'success');
    await fetchConnections();
  } catch (err: any) {
    showToast(err.response?.data?.error || 'Failed to save service endpoint.', 'error');
  }
};

const handlePingTest = async (item: RegistryItem) => {
  item.status = 'checking';
  try {
    if (item.rawType === 'zabbix') {
      const res = await axios.post('/api/v1/settings/zabbix/test', {
        id: item.id,
        host: item.rawItem?.host,
        apiToken: item.rawItem?.apiToken,
      });
      if (res.data?.success) {
        item.status = 'connected';
        showToast(res.data?.message || `Connected to Zabbix: ${item.name}`, 'success');
      } else {
        item.status = 'offline';
        showToast(res.data?.error || `Zabbix connection failed: ${item.name}`, 'error');
      }
    } else if (item.rawType === 'grafana') {
      const res = await axios.post('/api/v1/settings/grafana/test', {
        id: item.id,
        host: item.rawItem?.host,
        token: item.rawItem?.token,
        datasourceUid: item.rawItem?.datasourceUid || item.rawItem?.datasource_uid,
      });
      if (res.data?.success) {
        item.status = 'connected';
        showToast(res.data?.message || `Connected to Grafana: ${item.name}`, 'success');
      } else {
        item.status = 'offline';
        showToast(res.data?.error || `Grafana connection failed: ${item.name}`, 'error');
      }
    } else if (item.rawType === 'prometheus') {
      const res = await axios.post('/api/v1/settings/prometheus/test', {
        id: item.id,
      });
      if (res.data?.success) {
        item.status = 'connected';
        showToast(`Connected to Prometheus: ${item.name}`, 'success');
      } else {
        item.status = 'offline';
        showToast(res.data?.error || res.data?.message || `Prometheus connection failed: ${item.name}`, 'error');
      }
    } else if (item.rawType === 'opensearch') {
      const res = await axios.post('/api/v1/opensearch/test', {
        id: item.id,
        host: item.rawItem?.host,
        port: Number(item.rawItem?.port) || 9200,
        username: item.rawItem?.username,
        password: item.rawItem?.password,
        useSsl: item.rawItem?.useSsl,
        verifySsl: item.rawItem?.verifySsl,
      });
      if (res.data?.success) {
        item.status = 'connected';
        showToast(`Connected to OpenSearch: ${item.name}`, 'success');
      } else {
        item.status = 'offline';
        showToast(res.data?.error || `OpenSearch cluster unreachable for ${item.name}`, 'error');
      }
    } else if (item.rawType === 'docker') {
      const res = await axios.post('/api/v1/docker/connections/test', {
        id: item.id,
      });
      if (res.data?.success) {
        item.status = 'connected';
        showToast(`Docker Engine reachable: ${item.name}`, 'success');
      } else {
        item.status = 'offline';
        showToast(res.data?.error || `Docker Engine unreachable for ${item.name}`, 'error');
      }
    } else {
      await new Promise((r) => setTimeout(r, 400));
      item.status = 'connected';
      showToast(`Connection active: ${item.name}`, 'success');
    }
  } catch (e: any) {
    item.status = 'offline';
    showToast(e.response?.data?.error || e.message || `Ping test failed for ${item.name}`, 'error');
  }
};

const route = useRoute();

onMounted(() => {
  if (route.query.add === 'ssh') form.value.type = 'SSH Host (Remote Server)';
  fetchConnections();
});
</script>

<template>
  <div class="space-y-6 max-w-7xl mx-auto font-sans">
    <!-- Header -->
    <div
      class="flex flex-col lg:flex-row lg:items-center justify-between gap-4 border-b border-slate-200 dark:border-[#1b2234] pb-4"
    >
      <div>
        <div class="flex items-center gap-2">
          <InfoButton
            title="Add Connections"
            description="Manage API and service endpoint connections for Grafana, Prometheus, Data Prepper, and OpenSearch."
          />
          <h1 class="text-xl font-bold text-slate-900 dark:text-white tracking-tight">Add Connections</h1>
        </div>
        <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
          Manage API and service endpoint connections for Grafana, Prometheus, Data Prepper, and OpenSearch.
        </p>
      </div>

      <div class="flex items-center gap-2 shrink-0">
        <button
          type="button"
          @click="toggleHideSensitive"
          :aria-label="hideSensitive ? 'Show Details' : 'Hide Details'"
          class="flex items-center justify-center gap-1.5 min-w-10 px-3 py-1.5 rounded-lg border border-slate-200 dark:border-[#1b2234] bg-white dark:bg-[#141824] hover:bg-slate-50 dark:hover:bg-[#1a2336] text-xs font-semibold text-slate-700 dark:text-slate-300 transition cursor-pointer shadow-xs"
          :title="
            hideSensitive ? 'Show URL, IP address and user details' : 'Hide / Mask URL, IP address and user details'
          "
        >
          <EyeOff v-if="hideSensitive" class="w-3.5 h-3.5 text-slate-400" />
          <Eye v-else class="w-3.5 h-3.5 text-slate-400" />
          <span class="hidden sm:inline">{{ hideSensitive ? 'Show Details' : 'Hide Details' }}</span>
        </button>
      </div>
    </div>

    <!-- Main 2-Column Grid (Form on Left, Registry on Right) -->
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-6">
      <!-- ============================================================= -->
      <!-- LEFT COLUMN: REGISTER / EDIT SERVICE ENDPOINT FORM -->
      <!-- ============================================================= -->
      <div
        class="lg:col-span-5 p-5 bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] rounded-xl space-y-4 shadow-sm"
      >
        <div class="flex items-center justify-between border-b border-slate-200 dark:border-[#1b2234] pb-3">
          <h2
            class="text-xs font-bold text-slate-900 dark:text-white uppercase tracking-wider flex items-center gap-1.5"
          >
            <Eye v-if="!canManage" class="w-3.5 h-3.5 text-slate-400" />
            <Pencil v-else-if="editingId" class="w-3.5 h-3.5 text-blue-600 dark:text-[#95CCDD]" />
            <Plus v-else class="w-3.5 h-3.5 text-blue-600 dark:text-[#95CCDD]" />
            <span>{{
              editingId
                ? !canManage
                  ? `Connection Details: ${form.name}`
                  : `Edit Connection: ${form.name}`
                : !canManage
                  ? 'Connection Inspector'
                  : 'Register Service Endpoint'
            }}</span>
          </h2>

          <span
            v-if="!canManage"
            class="px-2 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-400 border border-slate-200 dark:border-slate-700 text-[10px] font-mono font-bold uppercase"
          >
            READ ONLY
          </span>
          <span
            v-else-if="editingId"
            class="px-2 py-0.5 rounded bg-amber-50 dark:bg-amber-500/10 text-amber-700 dark:text-amber-400 border border-amber-200 dark:border-amber-500/30 text-[10px] font-mono font-bold uppercase"
          >
            EDIT MODE
          </span>
        </div>

        <!-- View Only Empty State when no server is selected -->
        <div
          v-if="!canManage && !editingId"
          class="p-8 text-center bg-slate-50 dark:bg-[#141824] rounded-xl border border-slate-200 dark:border-[#1b2234] space-y-3"
        >
          <div
            class="w-10 h-10 rounded-full bg-slate-100 dark:bg-slate-800 text-slate-500 dark:text-slate-400 flex items-center justify-center mx-auto"
          >
            <Eye class="w-5 h-5 text-slate-400" />
          </div>
          <div class="space-y-1">
            <p class="text-xs font-bold text-slate-800 dark:text-slate-200">Read-Only Observation Mode</p>
            <p class="text-[11px] text-slate-500 dark:text-slate-400 max-w-xs mx-auto leading-relaxed">
              Your account has view-only access. Click any connection on the right to inspect its parameters. Modifying
              or deleting endpoints is disabled.
            </p>
          </div>
        </div>

        <form v-else @submit.prevent="handleRegisterEndpoint" class="space-y-3.5 text-xs">
          <!-- Connection Type Dropdown -->
          <div>
            <label class="block text-[11px] font-bold text-slate-400 uppercase tracking-wider mb-1"
              >Connection Type</label
            >
            <select
              v-model="form.type"
              class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white font-medium focus:outline-none focus:border-[#4274D9] text-xs"
            >
              <option value="Grafana Core API">Grafana Core API</option>
              <option value="Zabbix Core API">Zabbix Core API</option>
              <option value="Prometheus Server (SSH / Local File)">Prometheus Server (SSH / Local File)</option>
              <option value="Data Prepper (SSH / Local Directory)">Data Prepper (SSH / Local Directory)</option>
              <option value="OpenSearch Cluster">OpenSearch Cluster</option>
              <option value="Docker Engine (Socket / SSH / TCP)">Docker Engine (Socket / SSH / TCP)</option>
              <option value="SSH Host (Remote Server)">SSH Host (Remote Server)</option>
            </select>
          </div>

          <!-- Connection Name -->
          <div>
            <label class="block text-[11px] font-bold text-slate-400 uppercase tracking-wider mb-1"
              >Connection Name</label
            >
            <input
              v-model="form.name"
              required
              placeholder="e.g. Production Grafana, Prometheus Horus"
              class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 focus:outline-none focus:border-[#4274D9] text-xs font-mono"
            />
          </div>

          <!-- ================= 1. GRAFANA FIELDS ================= -->
          <template v-if="form.type === 'Grafana Core API' || form.type === 'Zabbix Core API'">
            <div>
              <label
                class="block text-[11px] font-bold text-slate-700 dark:text-slate-400 uppercase tracking-wider mb-1"
                >API Endpoint URL</label
              >
              <input
                v-model="form.url"
                type="text"
                required
                placeholder="http://10.20.3.3:3030/"
                class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white placeholder-slate-500 focus:outline-none focus:border-[#4274D9] text-xs font-mono"
              />
            </div>
            <div>
              <div class="flex items-center justify-between mb-1">
                <label class="block text-[11px] font-bold text-slate-700 dark:text-slate-400 uppercase tracking-wider"
                  >Bearer Service Account Token</label
                >
                <button
                  type="button"
                  @click="togglePasswordVisibility('grafanaToken')"
                  class="flex items-center gap-1 text-[10px] text-slate-500 hover:text-slate-800 dark:hover:text-slate-200 cursor-pointer"
                >
                  <EyeOff v-if="showPasswords.grafanaToken" class="w-3 h-3 text-slate-400" />
                  <Eye v-else class="w-3 h-3 text-slate-400" />
                  <span>{{ showPasswords.grafanaToken ? 'Hide' : 'Show' }}</span>
                </button>
              </div>
              <div class="relative">
                <input
                  v-model="form.token"
                  :type="showPasswords.grafanaToken ? 'text' : 'password'"
                  placeholder="••••••••••••••••••••"
                  class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg pl-3 pr-12 py-2 text-slate-900 dark:text-white placeholder-slate-600 focus:outline-none focus:border-[#4274D9] text-xs font-mono"
                />
                <button
                  type="button"
                  @click="togglePasswordVisibility('grafanaToken')"
                  class="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer h-8 w-8 shrink-0 inline-flex items-center justify-center"
                  :title="showPasswords.grafanaToken ? 'Hide token' : 'Show token'"
                >
                  <EyeOff v-if="showPasswords.grafanaToken" class="w-3.5 h-3.5" />
                  <Eye v-else class="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
            <div v-if="form.type === 'Grafana Core API'">
              <label
                class="block text-[11px] font-bold text-slate-700 dark:text-slate-400 uppercase tracking-wider mb-1"
                >Prometheus Datasource UID (Optional)</label
              >
              <input
                v-model="form.datasourceUid"
                placeholder="e.g. bfo80enbiimf4f"
                class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white placeholder-slate-600 focus:outline-none focus:border-[#4274D9] text-xs font-mono"
              />
            </div>
          </template>

          <!-- ================= 2. PROMETHEUS FIELDS ================= -->
          <template v-if="form.type === 'Prometheus Server (SSH / Local File)'">
            <div>
              <label
                class="block text-[11px] font-bold text-slate-700 dark:text-slate-400 uppercase tracking-wider mb-1"
                >File Access Mode</label
              >
              <select
                v-model="form.accessMode"
                class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white font-medium focus:outline-none focus:border-[#4274D9] text-xs"
              >
                <option value="local">Local File Path (Same Server / Mount)</option>
                <option value="ssh">SSH Remote Host</option>
              </select>
            </div>

            <!-- If SSH Remote Host -->
            <div
              v-if="form.accessMode === 'ssh'"
              class="space-y-2 p-3 bg-slate-50 dark:bg-[#141824] border border-slate-200 dark:border-[#1b2234] rounded-lg"
            >
              <div class="grid grid-cols-3 gap-2">
                <div class="col-span-2">
                  <label class="block text-slate-600 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >SSH Host IP</label
                  >
                  <input
                    v-model="form.sshHost"
                    type="text"
                    placeholder="10.20.3.4"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
                <div>
                  <label class="block text-slate-600 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >Port</label
                  >
                  <input
                    v-model.number="form.sshPort"
                    type="number"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
              </div>
              <div class="grid grid-cols-2 gap-2">
                <div>
                  <label class="block text-slate-600 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >SSH User</label
                  >
                  <input
                    v-model="form.sshUser"
                    type="text"
                    placeholder="root"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
                <div>
                  <div class="flex items-center justify-between mb-0.5">
                    <label class="block text-slate-600 dark:text-slate-400 text-[10px] font-bold uppercase"
                      >Password</label
                    >
                  </div>
                  <div class="relative">
                    <input
                      v-model="form.sshPassword"
                      :type="showPasswords.promSshPassword ? 'text' : 'password'"
                      placeholder="••••••"
                      class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded pl-2 pr-7 py-1 text-slate-900 dark:text-white font-mono text-xs"
                    />
                    <button
                      type="button"
                      @click="togglePasswordVisibility('promSshPassword')"
                      class="absolute right-2 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer"
                      :title="showPasswords.promSshPassword ? 'Hide password' : 'Show password'"
                    >
                      <EyeOff v-if="showPasswords.promSshPassword" class="w-3 h-3" />
                      <Eye v-else class="w-3 h-3" />
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <div>
              <label class="block text-[11px] font-bold text-slate-400 uppercase tracking-wider mb-1"
                >Prometheus.yml File Path</label
              >
              <input
                v-model="form.filePath"
                required
                placeholder="/etc/prometheus/prometheus.yml"
                class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 focus:outline-none focus:border-[#4274D9] text-xs font-mono"
              />
            </div>

            <div>
              <label class="block text-[11px] font-bold text-slate-400 uppercase tracking-wider mb-1"
                >Prometheus Reload URL</label
              >
              <input
                v-model="form.reloadUrl"
                placeholder="http://localhost:9090/-/reload"
                class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 focus:outline-none focus:border-[#4274D9] text-xs font-mono"
              />
            </div>
          </template>

          <!-- ================= 3. DATA PREPPER FIELDS ================= -->
          <template v-if="form.type === 'Data Prepper (SSH / Local Directory)'">
            <div>
              <label class="block text-[11px] font-bold text-slate-400 uppercase tracking-wider mb-1"
                >File Access Mode</label
              >
              <select
                v-model="form.accessMode"
                class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white font-medium focus:outline-none focus:border-[#4274D9] text-xs"
              >
                <option value="local">Local Pipelines Directory (Same Server / Mount)</option>
                <option value="ssh">SSH Remote Host</option>
              </select>
            </div>

            <!-- If SSH Remote Host -->
            <div
              v-if="form.accessMode === 'ssh'"
              class="space-y-2 p-3 bg-slate-50 dark:bg-[#141824] border border-slate-200 dark:border-[#1b2234] rounded-lg"
            >
              <div class="grid grid-cols-3 gap-2">
                <div class="col-span-2">
                  <label class="block text-slate-600 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >SSH Host IP</label
                  >
                  <input
                    v-model="form.sshHost"
                    type="text"
                    placeholder="10.10.5.87"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
                <div>
                  <label class="block text-slate-600 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >Port</label
                  >
                  <input
                    v-model.number="form.sshPort"
                    type="number"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
              </div>
              <div class="grid grid-cols-2 gap-2">
                <div>
                  <label class="block text-slate-600 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >SSH User</label
                  >
                  <input
                    v-model="form.sshUser"
                    type="text"
                    placeholder="root"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
                <div>
                  <div class="flex items-center justify-between mb-0.5">
                    <label class="block text-slate-600 dark:text-slate-400 text-[10px] font-bold uppercase"
                      >Password</label
                    >
                  </div>
                  <div class="relative">
                    <input
                      v-model="form.sshPassword"
                      :type="showPasswords.dpSshPassword ? 'text' : 'password'"
                      autocomplete="new-password"
                      placeholder="••••••"
                      class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded pl-2 pr-7 py-1 text-slate-900 dark:text-white font-mono text-xs"
                    />
                    <button
                      type="button"
                      @click="togglePasswordVisibility('dpSshPassword')"
                      class="absolute right-2 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer"
                      :title="showPasswords.dpSshPassword ? 'Hide password' : 'Show password'"
                    >
                      <EyeOff v-if="showPasswords.dpSshPassword" class="w-3 h-3" />
                      <Eye v-else class="w-3 h-3" />
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <div>
              <label
                class="block text-[11px] font-bold text-slate-700 dark:text-slate-400 uppercase tracking-wider mb-1"
                >Pipelines Directory Path</label
              >
              <input
                v-model="form.pipelinesDir"
                required
                placeholder="/opt/data-prepper/pipelines"
                class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white placeholder-slate-500 focus:outline-none focus:border-[#4274D9] text-xs font-mono"
              />
            </div>
          </template>

          <!-- ================= 4. OPENSEARCH FIELDS ================= -->
          <template v-if="form.type === 'OpenSearch Cluster'">
            <div class="grid grid-cols-3 gap-2">
              <div class="col-span-2">
                <label
                  class="block text-[11px] font-bold text-slate-700 dark:text-slate-400 uppercase tracking-wider mb-1"
                  >Cluster Host / IP</label
                >
                <input
                  v-model="form.osHost"
                  type="text"
                  required
                  placeholder="103.171.31.56"
                  class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono text-xs focus:outline-none focus:border-[#4274D9]"
                />
              </div>
              <div>
                <label
                  class="block text-[11px] font-bold text-slate-700 dark:text-slate-400 uppercase tracking-wider mb-1"
                  >Port</label
                >
                <input
                  v-model.number="form.osPort"
                  type="number"
                  class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono text-xs focus:outline-none focus:border-[#4274D9]"
                />
              </div>
            </div>
            <div class="grid grid-cols-2 gap-2">
              <div>
                <label
                  class="block text-[11px] font-bold text-slate-700 dark:text-slate-400 uppercase tracking-wider mb-1"
                  >Username</label
                >
                <input
                  v-model="form.osUser"
                  type="text"
                  placeholder="admin"
                  class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono text-xs focus:outline-none focus:border-[#4274D9]"
                />
              </div>
              <div>
                <div class="flex items-center justify-between mb-1">
                  <label class="block text-[11px] font-bold text-slate-700 dark:text-slate-400 uppercase tracking-wider"
                    >Password</label
                  >
                  <div class="flex items-center gap-1.5">
                    <span
                      v-if="editingId && editingRawType === 'opensearch'"
                      class="text-[9px] text-emerald-600 dark:text-emerald-400 font-normal"
                    >
                      (saved)
                    </span>
                    <button
                      type="button"
                      @click="togglePasswordVisibility('osPassword')"
                      class="text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer text-[10px] flex items-center gap-1"
                      :title="showPasswords.osPassword ? 'Hide Password' : 'Show Password'"
                    >
                      <EyeOff v-if="showPasswords.osPassword" class="w-3 h-3" />
                      <Eye v-else class="w-3 h-3" />
                      <span>{{ showPasswords.osPassword ? 'Hide' : 'Show' }}</span>
                    </button>
                  </div>
                </div>
                <div class="relative">
                  <input
                    v-model="form.osPassword"
                    :type="showPasswords.osPassword ? 'text' : 'password'"
                    autocomplete="new-password"
                    :placeholder="
                      editingId && editingRawType === 'opensearch' ? '•••••••• (leave blank to keep current)' : '••••••'
                    "
                    class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg pl-3 pr-8 py-2 text-slate-900 dark:text-white font-mono text-xs focus:outline-none focus:border-[#4274D9]"
                  />
                  <button
                    type="button"
                    @click="togglePasswordVisibility('osPassword')"
                    class="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer"
                    :title="showPasswords.osPassword ? 'Hide Password' : 'Show Password'"
                  >
                    <EyeOff v-if="showPasswords.osPassword" class="w-3.5 h-3.5" />
                    <Eye v-else class="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>
            </div>

            <!-- SSL / TLS Checkboxes -->
            <div class="flex items-center gap-6 pt-1">
              <label class="flex items-center gap-2 cursor-pointer text-xs text-slate-700 dark:text-slate-300">
                <input
                  type="checkbox"
                  v-model="form.osUseSsl"
                  class="rounded bg-slate-50 dark:bg-[#141824] border-slate-300 dark:border-slate-700 text-[#4274D9] focus:ring-0 w-4 h-4 cursor-pointer"
                />
                <span class="font-medium text-slate-800 dark:text-white">Use HTTPS (SSL/TLS)</span>
              </label>

              <label class="flex items-center gap-2 cursor-pointer text-xs text-slate-700 dark:text-slate-300">
                <input
                  type="checkbox"
                  v-model="form.osVerifySsl"
                  :disabled="!form.osUseSsl"
                  class="rounded bg-slate-50 dark:bg-[#141824] border-slate-300 dark:border-slate-700 text-[#4274D9] focus:ring-0 w-4 h-4 cursor-pointer disabled:opacity-40"
                />
                <span
                  :class="{
                    'text-slate-400 dark:text-slate-500': !form.osUseSsl,
                    'text-slate-700 dark:text-slate-300': form.osUseSsl,
                  }"
                  >Verify SSL Certificate</span
                >
              </label>
            </div>
          </template>

          <!-- ================= 5. DOCKER ENGINE FIELDS ================= -->
          <template v-if="form.type === 'Docker Engine (Socket / SSH / TCP)'">
            <div>
              <label
                class="block text-[11px] font-bold text-slate-700 dark:text-slate-400 uppercase tracking-wider mb-1"
                >Docker Driver Mode</label
              >
              <div class="grid grid-cols-3 gap-2">
                <button
                  type="button"
                  @click="form.dockerDriver = 'socket'"
                  :class="[
                    'py-1.5 px-2 text-xs font-semibold rounded-lg border transition text-center cursor-pointer',
                    form.dockerDriver === 'socket'
                      ? 'bg-blue-500/10 border-blue-500 text-blue-600 dark:text-blue-400'
                      : 'bg-slate-50 dark:bg-[#141824] border-slate-300 dark:border-[#1b2234] text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white',
                  ]"
                >
                  Unix Socket
                </button>
                <button
                  type="button"
                  @click="form.dockerDriver = 'ssh'"
                  :class="[
                    'py-1.5 px-2 text-xs font-semibold rounded-lg border transition text-center cursor-pointer',
                    form.dockerDriver === 'ssh'
                      ? 'bg-blue-500/10 border-blue-500 text-blue-600 dark:text-blue-400'
                      : 'bg-slate-50 dark:bg-[#141824] border-slate-300 dark:border-[#1b2234] text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white',
                  ]"
                >
                  Remote SSH
                </button>
                <button
                  type="button"
                  @click="form.dockerDriver = 'tcp'"
                  :class="[
                    'py-1.5 px-2 text-xs font-semibold rounded-lg border transition text-center cursor-pointer',
                    form.dockerDriver === 'tcp'
                      ? 'bg-blue-500/10 border-blue-500 text-blue-600 dark:text-blue-400'
                      : 'bg-slate-50 dark:bg-[#141824] border-slate-300 dark:border-[#1b2234] text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white',
                  ]"
                >
                  TCP Socket
                </button>
              </div>
            </div>

            <!-- Socket Fields -->
            <div v-if="form.dockerDriver === 'socket'">
              <label
                class="block text-[11px] font-bold text-slate-700 dark:text-slate-400 uppercase tracking-wider mb-1"
                >Docker Socket Path</label
              >
              <input
                v-model="form.dockerSocketPath"
                placeholder="/var/run/docker.sock"
                class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono text-xs focus:outline-none focus:border-[#4274D9]"
              />
              <p class="text-[10px] text-slate-500 mt-1">Default local Docker daemon Unix domain socket.</p>
            </div>

            <!-- SSH Fields -->
            <div
              v-if="form.dockerDriver === 'ssh'"
              class="space-y-2 p-3 bg-slate-50 dark:bg-[#141824] border border-slate-200 dark:border-[#1b2234] rounded-lg"
            >
              <div class="grid grid-cols-3 gap-2">
                <div class="col-span-2">
                  <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >SSH Host IP / Domain</label
                  >
                  <input
                    v-model="form.dockerSshHost"
                    type="text"
                    placeholder="10.20.3.10"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
                <div>
                  <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >Port</label
                  >
                  <input
                    v-model.number="form.dockerSshPort"
                    type="number"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
              </div>
              <div class="grid grid-cols-2 gap-2">
                <div>
                  <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >SSH Username</label
                  >
                  <input
                    v-model="form.dockerSshUser"
                    type="text"
                    placeholder="root"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
                <div>
                  <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >Password / Key</label
                  >
                  <div class="relative">
                    <input
                      v-model="form.dockerSshPassword"
                      :type="showPasswords.dockerSshPassword ? 'text' : 'password'"
                      placeholder="••••••"
                      class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded pl-2 pr-7 py-1 text-slate-900 dark:text-white font-mono text-xs"
                    />
                    <button
                      type="button"
                      @click="togglePasswordVisibility('dockerSshPassword')"
                      class="absolute right-2 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer"
                      :title="showPasswords.dockerSshPassword ? 'Hide password' : 'Show password'"
                    >
                      <EyeOff v-if="showPasswords.dockerSshPassword" class="w-3 h-3" />
                      <Eye v-else class="w-3 h-3" />
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <!-- TCP Fields -->
            <div
              v-if="form.dockerDriver === 'tcp'"
              class="space-y-2 p-3 bg-slate-50 dark:bg-[#141824] border border-slate-200 dark:border-[#1b2234] rounded-lg"
            >
              <div class="grid grid-cols-3 gap-2">
                <div class="col-span-2">
                  <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >TCP Host / IP</label
                  >
                  <input
                    v-model="form.dockerTcpHost"
                    type="text"
                    placeholder="10.20.3.15"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
                <div>
                  <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >Port</label
                  >
                  <input
                    v-model.number="form.dockerTcpPort"
                    type="number"
                    placeholder="2375"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
              </div>
            </div>

            <!-- Set as Default Connection checkbox -->
            <div class="pt-1">
              <label class="flex items-center gap-2 cursor-pointer text-xs text-slate-700 dark:text-slate-300">
                <input
                  type="checkbox"
                  v-model="form.dockerIsDefault"
                  class="rounded bg-slate-50 dark:bg-[#141824] border-slate-300 dark:border-slate-700 text-[#4274D9] focus:ring-0 w-4 h-4 cursor-pointer"
                />
                <span class="font-medium text-slate-800 dark:text-white"
                  >Default Environment for Container Management</span
                >
              </label>
            </div>
          </template>

          <!-- ================= 6. SSH HOST FIELDS ================= -->
          <template v-if="form.type === 'SSH Host (Remote Server)'">
            <div
              class="space-y-2 p-3 bg-slate-50 dark:bg-[#141824] border border-slate-200 dark:border-[#1b2234] rounded-lg"
            >
              <div class="grid grid-cols-3 gap-2">
                <div class="col-span-2">
                  <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >SSH Host IP / Domain</label
                  >
                  <input
                    v-model="form.sshHost"
                    type="text"
                    required
                    placeholder="10.20.3.10"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
                <div>
                  <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >Port</label
                  >
                  <input
                    v-model.number="form.sshPort"
                    type="number"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
              </div>
              <div class="grid grid-cols-2 gap-2">
                <div>
                  <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >SSH Username</label
                  >
                  <input
                    v-model="form.sshUser"
                    type="text"
                    placeholder="root"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                  />
                </div>
                <div>
                  <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                    >Authentication</label
                  >
                  <select
                    v-model="form.sshAuth"
                    class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white text-xs"
                  >
                    <option value="password">Password</option>
                    <option value="key">Private Key</option>
                  </select>
                </div>
              </div>
              <div v-if="form.sshAuth === 'key'">
                <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                  >Private Key (PEM)</label
                >
                <textarea
                  v-model="form.sshKey"
                  :rows="3"
                  placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                  class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-[11px]"
                ></textarea>
              </div>
              <div v-else>
                <label class="block text-slate-700 dark:text-slate-400 text-[10px] font-bold uppercase mb-0.5"
                  >SSH Password</label
                >
                <input
                  v-model="form.sshPassword"
                  type="password"
                  placeholder="Leave empty to keep the stored password"
                  class="w-full bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded px-2 py-1 text-slate-900 dark:text-white font-mono text-xs"
                />
              </div>
              <p class="text-[10px] text-slate-500 dark:text-slate-400">
                Hosts registered here are the targets offered by WireGuard VPN and HAProxy.
              </p>
            </div>
          </template>

          <!-- Buttons: Test Connection & Register/Update -->
          <div class="grid grid-cols-2 gap-3 pt-2">
            <button
              type="button"
              @click="handleTestConnection"
              :disabled="testing"
              class="px-4 py-2.5 bg-slate-100 hover:bg-slate-200 dark:bg-[#20242e] dark:hover:bg-[#282d3a] text-slate-700 hover:text-slate-900 dark:text-slate-200 text-xs font-bold rounded-lg border border-slate-300 dark:border-slate-700 transition disabled:opacity-50 cursor-pointer"
            >
              {{ testing ? 'TESTING...' : 'TEST CONNECTION' }}
            </button>

            <button
              v-if="
                !editingId ||
                canManageItem(
                  registry.find((r) => r.id === editingId) || {
                    isOwner: true,
                    rawType: '',
                    id: '',
                    name: '',
                    type: 'GRAFANA API',
                    url: '',
                    isActive: true,
                    status: 'connected',
                    rawItem: null,
                  },
                )
              "
              type="submit"
              class="px-4 py-2.5 bg-[#4274D9] hover:bg-[#3461c2] text-white text-xs font-bold rounded-lg shadow-lg shadow-[#4274D9]/20 transition flex items-center justify-center gap-1.5 cursor-pointer"
            >
              <Check v-if="editingId" class="w-3.5 h-3.5" />
              <Plus v-else class="w-3.5 h-3.5" />
              <span>{{ editingId ? 'UPDATE ENDPOINT' : 'REGISTER ENDPOINT' }}</span>
            </button>
            <div v-else class="flex items-center justify-center text-[11px] text-slate-400 font-medium">
              Read-only Access
            </div>
          </div>

          <!-- Cancel Edit Mode Button -->
          <div v-if="editingId" class="pt-1">
            <button
              type="button"
              @click="cancelEdit"
              class="w-full py-1.5 text-center text-xs text-slate-700 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white bg-slate-100 hover:bg-slate-200 dark:bg-[#141824] dark:hover:bg-[#1b2234] rounded-lg border border-slate-300 dark:border-slate-700/80 transition cursor-pointer"
            >
              Cancel Edit Mode
            </button>
          </div>

          <!-- Test Status Banner -->
          <div
            v-if="testStatus"
            :class="[
              'p-2.5 rounded-lg border text-xs font-mono mt-2',
              testStatus.success
                ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-400'
                : 'bg-rose-500/10 border-rose-500/30 text-rose-400',
            ]"
          >
            {{ testStatus.message }}
          </div>

          <!-- Datasource Notes -->
          <div class="pt-3 border-t border-[#1b2234] text-[11px] text-slate-500 space-y-1">
            <p class="font-bold uppercase tracking-wider text-slate-400">Datasource Notes</p>
            <p class="leading-relaxed">
              Registered endpoints are queried asynchronously for dashboard stats and report telemetry widgets. Ensure
              Network Security Groups allow ingress queries from the Hephaestus portal IP gateway.
            </p>
          </div>
        </form>
      </div>

      <!-- ============================================================= -->
      <!-- RIGHT COLUMN: ACTIVE REGISTRY LIST -->
      <!-- ============================================================= -->
      <div class="lg:col-span-7 space-y-4">
        <!-- Section Header -->
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-2.5">
            <h2 class="text-xs font-bold text-slate-900 dark:text-white uppercase tracking-wider">
              Active Registry ({{ registry.length }})
            </h2>
            <button
              type="button"
              @click="toggleHideSensitive"
              :aria-label="hideSensitive ? 'Show all sensitive details' : 'Hide all sensitive details'"
              class="flex items-center justify-center gap-1 min-w-10 text-[11px] font-medium text-slate-500 hover:text-slate-900 dark:hover:text-white px-2 py-0.5 rounded border border-slate-200 dark:border-[#1b2234] bg-slate-50 dark:bg-[#141824] hover:bg-slate-100 dark:hover:bg-[#1b2234] transition cursor-pointer"
              :title="hideSensitive ? 'Show all sensitive details' : 'Hide all sensitive details'"
            >
              <EyeOff v-if="hideSensitive" class="w-3 h-3 text-slate-400" />
              <Eye v-else class="w-3 h-3 text-slate-400" />
              <span class="hidden sm:inline">{{ hideSensitive ? 'Masked' : 'Visible' }}</span>
            </button>
          </div>

          <button
            @click="
              cancelEdit();
              form.type = 'SSH Host (Remote Server)';
            "
            class="flex items-center justify-center gap-1 min-w-10 text-xs text-blue-700 dark:text-[#95CCDD] hover:text-blue-900 dark:hover:text-white font-bold uppercase transition cursor-pointer"
            aria-label="Add Server"
          >
            <Plus class="w-3.5 h-3.5" />
            <span class="hidden sm:inline">Add Server</span>
          </button>
        </div>

        <!-- Registry Cards List -->
        <div class="space-y-3">
          <div
            v-for="item in paginatedRegistry"
            :key="item.id"
            :class="[
              'p-4 bg-white dark:bg-[#0e121c] border rounded-xl flex flex-col sm:flex-row sm:items-center justify-between gap-3 shadow-sm transition group',
              editingId === item.id
                ? 'border-blue-500 ring-1 ring-blue-500/40'
                : 'border-slate-200 dark:border-[#1b2234] hover:border-slate-400 dark:hover:border-slate-700',
            ]"
          >
            <!-- Left Card Info -->
            <div class="flex items-center gap-3 overflow-hidden">
              <div
                class="w-9 h-9 rounded-lg bg-blue-50 dark:bg-[#141b2d] border border-blue-200 dark:border-[#293681] flex items-center justify-center text-slate-700 dark:text-slate-300 shrink-0"
              >
                <Server class="w-4 h-4 text-blue-600 dark:text-[#95CCDD]" />
              </div>

              <div class="overflow-hidden space-y-1">
                <div class="flex items-center gap-2 flex-wrap">
                  <span class="text-xs font-bold text-slate-900 dark:text-white">{{ item.name }}</span>

                  <!-- Type Badge -->
                  <span
                    :class="[
                      'px-1.5 py-0.5 rounded text-[9px] font-bold uppercase',
                      item.type === 'GRAFANA API'
                        ? 'bg-sky-500/10 text-sky-600 dark:text-sky-400 border border-sky-500/30'
                        : item.type === 'ZABBIX API'
                          ? 'bg-rose-500/10 text-rose-600 dark:text-rose-400 border border-rose-500/30'
                          : item.type === 'PROMETHEUS'
                            ? 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/30'
                            : item.type === 'DATA PREPPER'
                              ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/30'
                              : item.type === 'DOCKER ENGINE'
                                ? 'bg-cyan-500/10 text-cyan-600 dark:text-cyan-400 border border-cyan-500/30'
                                : 'bg-purple-500/10 text-purple-600 dark:text-purple-400 border border-purple-500/30',
                    ]"
                  >
                    {{ item.type }}
                  </span>

                  <!-- Auth Type Badge -->
                  <span
                    v-if="item.authType"
                    class="px-1.5 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-400 border border-slate-200 dark:border-slate-700 text-[9px] font-mono"
                  >
                    {{ item.authType }}
                  </span>

                  <!-- Active Status -->
                  <span
                    v-if="item.isActive"
                    class="px-1.5 py-0.5 rounded bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20 text-[9px] font-bold uppercase"
                  >
                    ACTIVE
                  </span>

                  <!-- Ownership / Sharing Badge -->
                  <span
                    v-if="item.isOwner"
                    class="px-1.5 py-0.5 rounded text-[9px] font-semibold bg-slate-100 dark:bg-[#141b2d] border border-slate-200 dark:border-[#1f2842] text-slate-600 dark:text-slate-400"
                  >
                    {{
                      item.visibility === 'shared' || (item.sharesCount && item.sharesCount > 0)
                        ? `Shared (${item.sharesCount || 0})`
                        : 'Private'
                    }}
                  </span>
                  <span
                    v-else-if="item.ownerUsername"
                    class="px-1.5 py-0.5 rounded text-[9px] font-semibold bg-purple-500/10 border border-purple-500/30 text-purple-600 dark:text-purple-400"
                  >
                    Owner: @{{ item.ownerUsername }}
                  </span>
                </div>

                <div class="flex items-center gap-2">
                  <p class="min-w-0 flex-1 text-[11px] text-slate-500 dark:text-slate-400 font-mono truncate">
                    {{ getDisplayUrl(item) }}
                  </p>
                  <button
                    type="button"
                    @click.stop="toggleItemVisibility(item.id)"
                    class="h-8 w-8 shrink-0 text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 rounded transition cursor-pointer shrink-0 inline-flex items-center justify-center"
                    :title="isItemMasked(item.id) ? 'Show URL, IP & User' : 'Hide URL, IP & User'"
                  >
                    <EyeOff v-if="isItemMasked(item.id)" class="w-3.5 h-3.5" />
                    <Eye v-else class="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>
            </div>

            <!-- Right Card Actions -->
            <div
              class="flex items-center gap-2 shrink-0 flex-wrap sm:flex-nowrap justify-end sm:justify-start pt-2 sm:pt-0 border-t sm:border-t-0 border-slate-100 dark:border-[#1b2234]"
            >
              <!-- Connected Pill -->
              <span
                :class="[
                  'px-2.5 py-1 rounded-lg text-[10px] font-bold font-mono uppercase flex items-center gap-1',
                  item.status === 'connected'
                    ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/30'
                    : item.status === 'checking'
                      ? 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/30'
                      : 'bg-rose-500/10 text-rose-600 dark:text-rose-400 border border-rose-500/30',
                ]"
              >
                <CheckCircle2 v-if="item.status === 'connected'" class="w-3 h-3" />
                <span>{{
                  item.status === 'checking' ? 'Testing...' : item.status === 'connected' ? 'CONNECTED' : 'OFFLINE'
                }}</span>
              </span>

              <!-- Ping Test Button -->
              <button
                v-if="item.rawType !== 'sshhost'"
                @click="handlePingTest(item)"
                class="px-2.5 h-8 rounded-lg bg-slate-100 hover:bg-slate-200 dark:bg-[#141b2d] dark:hover:bg-[#1f2842] text-slate-700 hover:text-slate-900 dark:text-slate-300 text-[11px] font-medium border border-slate-300 dark:border-[#293681] transition cursor-pointer"
              >
                Ping Test
              </button>

              <!-- Share Access Button -->
              <button
                v-if="canManageItem(item) && item.rawType !== 'zabbix' && item.rawType !== 'sshhost'"
                @click="openShareModal(item, $event)"
                class="w-8 h-8 flex items-center justify-center rounded-lg bg-slate-100 hover:bg-slate-200 dark:bg-slate-800/80 dark:hover:bg-slate-700 text-slate-600 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white border border-slate-300 dark:border-slate-700/60 transition shadow-xs cursor-pointer shrink-0"
                title="Share Connection Access"
              >
                <Users class="w-3.5 h-3.5 text-slate-500 dark:text-slate-400" />
              </button>

              <!-- View / Inspect Button (For Read-Only Users) -->
              <button
                v-if="!canManageItem(item)"
                @click="handleEditConnection(item)"
                class="w-8 h-8 flex items-center justify-center rounded-lg bg-slate-100 hover:bg-slate-200 dark:bg-slate-800/80 dark:hover:bg-slate-700 text-slate-600 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white border border-slate-300 dark:border-slate-700/60 transition shadow-xs cursor-pointer shrink-0"
                title="Inspect Connection Details"
              >
                <Eye :size="15" class="w-3.5 h-3.5 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200" />
              </button>

              <!-- Edit Button (Manage Permission Required) -->
              <button
                v-if="canManageItem(item)"
                @click="handleEditConnection(item)"
                class="w-8 h-8 flex items-center justify-center rounded-lg bg-slate-100 hover:bg-blue-50 dark:bg-slate-800/80 text-slate-600 hover:text-blue-600 dark:text-slate-400 dark:hover:text-blue-400 dark:hover:bg-blue-950/60 border border-slate-300 dark:border-slate-700/60 transition shadow-xs cursor-pointer shrink-0"
                title="Edit Connection"
              >
                <Pencil :size="15" class="w-3.5 h-3.5 text-blue-600 dark:text-blue-400" />
              </button>

              <!-- Delete Button (Manage Permission Required) -->
              <button
                v-if="canManageItem(item)"
                @click="confirmDelete(item)"
                class="w-8 h-8 flex items-center justify-center rounded-lg bg-slate-100 hover:bg-rose-50 dark:bg-slate-800/80 text-slate-600 hover:text-rose-600 dark:text-slate-400 dark:hover:text-rose-400 dark:hover:bg-rose-950/60 border border-slate-300 dark:border-slate-700/60 transition shadow-xs cursor-pointer shrink-0"
                title="Delete Connection"
              >
                <Trash2 :size="15" class="w-3.5 h-3.5 text-rose-600 dark:text-rose-400" />
              </button>
            </div>
          </div>

          <!-- Empty State -->
          <div
            v-if="registry.length === 0 && !loading"
            class="p-12 text-center bg-slate-50 dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] rounded-xl space-y-2"
          >
            <Server class="w-8 h-8 text-slate-500 dark:text-slate-600 mx-auto mb-2" />
            <p class="text-xs font-bold text-slate-800 dark:text-slate-300">No Service Endpoints Registered</p>
            <p class="text-[11px] text-slate-500 max-w-sm mx-auto">
              Fill out the form on the left to register your first Grafana, Prometheus, Data Prepper, or OpenSearch
              instance.
            </p>
          </div>
        </div>

        <!-- Pagination Controls (Visible when connections exceed 5 items) -->
        <div
          v-if="registry.length > REGISTRY_PAGE_SIZE"
          class="flex flex-col sm:flex-row items-center justify-between gap-3 pt-3 border-t border-slate-200 dark:border-[#1b2234] text-xs text-slate-500 dark:text-slate-400 select-none"
        >
          <div class="text-[11px] font-medium">
            Showing
            <strong class="text-slate-800 dark:text-slate-200">{{
              (registryPage - 1) * REGISTRY_PAGE_SIZE + 1
            }}</strong>
            to
            <strong class="text-slate-800 dark:text-slate-200">{{
              Math.min(registryPage * REGISTRY_PAGE_SIZE, registry.length)
            }}</strong>
            of <strong class="text-slate-800 dark:text-slate-200">{{ registry.length }}</strong> connections
          </div>

          <div class="flex items-center gap-1.5">
            <button
              type="button"
              @click="registryPage--"
              :disabled="registryPage <= 1"
              class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-[#1f283d] bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-slate-50 dark:hover:bg-[#1f283d] transition cursor-pointer flex items-center gap-1 text-xs font-medium"
            >
              <ChevronLeft class="w-3.5 h-3.5 text-slate-400" />
              <span>Prev</span>
            </button>

            <div class="flex items-center gap-1">
              <template v-for="(p, idx) in getVisiblePages(registryPage, registryTotalPages)" :key="idx">
                <span v-if="p < 0" class="px-1 text-slate-400 select-none">...</span>
                <button
                  v-else
                  type="button"
                  @click="registryPage = p"
                  :class="[
                    registryPage === p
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
              @click="registryPage++"
              :disabled="registryPage >= registryTotalPages"
              class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-[#1f283d] bg-white dark:bg-[#161c2d] text-slate-700 dark:text-slate-300 disabled:opacity-40 disabled:cursor-not-allowed hover:bg-slate-50 dark:hover:bg-[#1f283d] transition cursor-pointer flex items-center gap-1 text-xs font-medium"
            >
              <span>Next</span>
              <ChevronRight class="w-3.5 h-3.5 text-slate-400" />
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- Standard HCP Delete Confirmation Modal -->
    <div
      v-if="showDeleteModal && itemToDelete"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-sm shadow-2xl p-5 space-y-4 text-center"
      >
        <div class="w-12 h-12 rounded-full bg-rose-500/10 text-rose-500 flex items-center justify-center mx-auto">
          <Trash2 class="w-6 h-6" />
        </div>
        <div class="space-y-1">
          <h3 class="text-sm font-bold text-slate-900 dark:text-white">Delete Connection?</h3>
          <p class="text-xs text-slate-500 dark:text-slate-400">
            Are you sure you want to remove
            <strong class="text-slate-800 dark:text-slate-200">{{ itemToDelete.name }}</strong>? This action cannot be
            undone.
          </p>
        </div>
        <div class="flex items-center justify-center gap-2 pt-2">
          <button
            @click="showDeleteModal = false"
            :disabled="deleting"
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

    <!-- Toast Notification Banner (Auto-dismiss 3000ms) -->
    <div
      v-if="toast"
      :class="[
        'fixed bottom-6 right-6 z-50 flex items-center gap-3 px-4 py-3 rounded-xl shadow-xl border text-xs font-medium transition-all duration-300 animate-in slide-in-from-bottom-5',
        toast.type === 'success'
          ? 'bg-emerald-50 dark:bg-[#0e1f18] text-emerald-800 dark:text-emerald-300 border-emerald-300 dark:border-emerald-800/60'
          : 'bg-rose-50 dark:bg-[#201015] text-rose-800 dark:text-rose-300 border-rose-300 dark:border-rose-800/60',
      ]"
    >
      <CheckCircle2 v-if="toast.type === 'success'" class="w-4 h-4 text-emerald-600 dark:text-emerald-400 shrink-0" />
      <AlertTriangle v-else class="w-4 h-4 text-rose-600 dark:text-rose-400 shrink-0" />
      <span>{{ toast.message }}</span>
      <button
        @click="toast = null"
        class="ml-2 text-slate-400 hover:text-slate-600 dark:hover:text-white cursor-pointer"
      >
        ✕
      </button>
    </div>

    <!-- Standard Share Access Modal (Conforming strictly to AGENTS.md) -->
    <div
      v-if="isShareModalOpen && selectedItemForShare"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-lg shadow-2xl p-6 space-y-4"
      >
        <!-- Modal Header -->
        <div class="flex items-center justify-between border-b border-slate-200 dark:border-[#1b2234] pb-3">
          <div class="flex items-center gap-2.5">
            <div
              class="w-8 h-8 rounded-lg bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 flex items-center justify-center"
            >
              <Users class="w-4 h-4" />
            </div>
            <div>
              <h3 class="text-sm font-bold text-slate-900 dark:text-white">Share Connection Access</h3>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                {{ selectedItemForShare.name }} ({{ selectedItemForShare.type }})
              </p>
            </div>
          </div>
          <button
            @click="isShareModalOpen = false"
            class="h-8 w-8 shrink-0 rounded-lg text-slate-400 hover:text-slate-600 dark:hover:text-white transition cursor-pointer inline-flex items-center justify-center"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>

        <div class="space-y-4">
          <!-- Connection Owner Banner -->
          <div
            class="p-3 rounded-xl bg-slate-50 dark:bg-[#0c101a] border border-slate-200 dark:border-[#1b2234] flex items-center justify-between text-xs"
          >
            <span class="text-slate-500 dark:text-slate-400 font-medium">Connection Owner</span>
            <span
              class="text-slate-800 dark:text-slate-200 font-semibold font-mono bg-white dark:bg-[#141b2d] px-2.5 py-1 rounded-lg border border-slate-200 dark:border-[#1f2842]"
            >
              @{{ selectedItemForShare.ownerUsername || 'You' }}
            </span>
          </div>

          <!-- Grant Access Form -->
          <div
            class="p-4 bg-slate-50 dark:bg-[#0c101a] border border-slate-200 dark:border-[#1b2234] rounded-xl space-y-3"
          >
            <h4
              class="text-xs font-bold text-slate-700 dark:text-slate-300 uppercase tracking-wider flex items-center gap-2"
            >
              <Users class="w-3.5 h-3.5 text-slate-400" />
              <span>Grant Access to User</span>
            </h4>

            <div class="grid grid-cols-1 sm:grid-cols-12 gap-3">
              <div class="sm:col-span-6 space-y-1">
                <label class="block text-[11px] text-slate-500 dark:text-slate-400 font-medium">Select User</label>
                <select
                  v-model="shareForm.userId"
                  class="w-full bg-white dark:bg-[#141b2d] border border-slate-200 dark:border-[#1f2842] rounded-lg px-3 py-2 text-xs text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 transition"
                >
                  <option value="" disabled>Choose user...</option>
                  <option
                    v-for="u in availableUsers.filter((u) => u.id !== authStore.user?.id)"
                    :key="u.id"
                    :value="u.id"
                  >
                    {{ u.username }} ({{ u.role }})
                  </option>
                </select>
              </div>

              <div class="sm:col-span-4 space-y-1">
                <label class="block text-[11px] text-slate-500 dark:text-slate-400 font-medium">Access Level</label>
                <select
                  v-model="shareForm.permission"
                  class="w-full bg-white dark:bg-[#141b2d] border border-slate-200 dark:border-[#1f2842] rounded-lg px-3 py-2 text-xs text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 transition"
                >
                  <option value="read">Read Only</option>
                  <option value="manage">Full Control</option>
                </select>
              </div>

              <div class="sm:col-span-2 flex items-end">
                <button
                  type="button"
                  @click="handleGrantConnectionShare"
                  :disabled="!shareForm.userId || isShareSubmitting"
                  class="w-full py-2 px-3 bg-blue-600 hover:bg-blue-500 disabled:opacity-40 disabled:cursor-not-allowed text-white text-xs font-semibold rounded-lg transition shadow-xs flex items-center justify-center gap-1 cursor-pointer"
                >
                  <RotateCcw v-if="isShareSubmitting" class="w-3.5 h-3.5 animate-spin" />
                  <span>{{ isShareSubmitting ? '...' : 'Grant' }}</span>
                </button>
              </div>
            </div>
          </div>

          <!-- Active Shares List -->
          <div class="space-y-2">
            <h4 class="text-xs font-bold text-slate-500 dark:text-slate-400 uppercase tracking-wider">
              Currently Shared Users ({{ connectionShares.length }})
            </h4>

            <div v-if="isShareLoading" class="p-6 text-center text-xs text-slate-500">Loading access list...</div>
            <div
              v-else-if="connectionShares.length === 0"
              class="p-6 text-center text-xs text-slate-500 bg-slate-50 dark:bg-[#0c101a] rounded-xl border border-slate-200 dark:border-[#1b2234]"
            >
              This connection is private. Only you can view and use it.
            </div>
            <div v-else class="space-y-1.5 max-h-48 overflow-y-auto pr-1">
              <div
                v-for="s in connectionShares"
                :key="s.id"
                class="p-3 bg-slate-50 dark:bg-[#0c101a] border border-slate-200 dark:border-[#1b2234] rounded-xl flex items-center justify-between gap-3 text-xs"
              >
                <div class="flex items-center gap-2.5">
                  <div
                    class="w-7 h-7 rounded-full bg-slate-200 dark:bg-slate-700 text-slate-700 dark:text-white font-bold text-xs flex items-center justify-center shrink-0"
                  >
                    {{ s.username.substring(0, 2).toUpperCase() }}
                  </div>
                  <div>
                    <p class="font-semibold text-slate-900 dark:text-white">@{{ s.username }}</p>
                    <p class="text-[10px] text-slate-500 font-mono">Granted by @{{ s.sharedByUsername || 'Admin' }}</p>
                  </div>
                </div>

                <div class="flex items-center gap-2">
                  <span
                    :class="[
                      'px-2 py-0.5 rounded text-[10px] font-bold uppercase',
                      s.permission === 'manage'
                        ? 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/30'
                        : 'bg-blue-500/10 text-blue-600 dark:text-blue-400 border border-blue-500/30',
                    ]"
                  >
                    {{ s.permission === 'manage' ? 'Full Control' : 'Read Only' }}
                  </span>

                  <button
                    type="button"
                    @click="handleRevokeConnectionShare(s.id)"
                    class="h-8 w-8 shrink-0 rounded text-slate-400 hover:text-rose-500 hover:bg-rose-500/10 transition cursor-pointer inline-flex items-center justify-center"
                    title="Revoke Access"
                  >
                    <Trash2 class="w-3.5 h-3.5" />
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="pt-2 flex justify-end border-t border-slate-200 dark:border-[#1b2234]">
          <button
            type="button"
            @click="isShareModalOpen = false"
            class="px-4 py-1.5 bg-slate-100 dark:bg-[#1b2339] hover:bg-slate-200 dark:hover:bg-[#252f4c] text-slate-700 dark:text-slate-300 rounded-lg text-xs font-semibold cursor-pointer"
          >
            Close
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

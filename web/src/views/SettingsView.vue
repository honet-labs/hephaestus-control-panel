<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, nextTick } from 'vue';
import { useRoute } from 'vue-router';
import axios from '@/lib/api';
import ThemeToggle from '../components/ThemeToggle.vue';
import InfoButton from '../components/InfoButton.vue';
import TelemetryExportSettings from '../components/TelemetryExportSettings.vue';
import { useAuthStore } from '../stores/auth';
import type { components } from '../types/api';
import {
  Settings,
  Users,
  Database,
  FileText,
  Plus,
  Trash2,
  Lock,
  CheckCircle2,
  AlertTriangle,
  RotateCw,
  Info,
  Activity,
  Search,
  Terminal,
  X,
  Copy,
  ShieldCheck,
  Shield,
  RefreshCw,
  Mail,
  Eye,
  Edit3,
  Network,
  HardDrive,
  Link2,
  Cpu,
  Code2,
  Layers,
  BarChart2,
  Monitor,
  Check,
  UserPlus,
  Radio,
  Boxes,
  Server,
  SlidersHorizontal,
  ChevronDown,
  ChevronRight,
  Download,
} from 'lucide-vue-next';

const route = useRoute();
const activeTab = ref<'services' | 'users' | 'smtp' | 'database' | 'telemetry' | 'security' | 'audit'>('services');
const canTelemetry = computed(() => authStore.can('opentelemetry_config', 'read'));

// =================================================================
// 1. STATUS SERVICES STATE & METHODS
// =================================================================
interface ServiceItem {
  id: string;
  name: string;
  status: 'running' | 'warning' | 'stopped';
  type: string;
  updated: string;
  description: string;
  moduleKey: string;
  elapsedSec?: number;
  threads: number;
  queued: number;
}

interface LogEntry {
  timestamp: string;
  level: string;
  module: string;
  message: string;
  error?: string;
  fields?: Record<string, any>;
}

const services = ref<ServiceItem[]>([
  {
    id: 'srv-icmp',
    name: 'Network Server (ICMP Ping Sweep)',
    status: 'running',
    type: 'Network Server (ICMP Ping Sweep)',
    updated: '4 seconds ago',
    description: 'Periodic ICMP ping sweep, packet loss & device latency poller across subnets',
    moduleKey: 'Network',
    elapsedSec: 4,
    threads: 20,
    queued: 0,
  },
  {
    id: 'srv-opensearch',
    name: 'Data Server (OpenSearch Poller)',
    status: 'running',
    type: 'Data Server (OpenSearch Poller)',
    updated: '5 seconds ago',
    description: 'Real-time OpenSearch cluster health, nodes performance stats, and shard telemetry',
    moduleKey: 'OpenSearch',
    elapsedSec: 5,
    threads: 5,
    queued: 0,
  },
  {
    id: 'srv-backup',
    name: 'Backup & Restore Engine (Databases & Docker Containers)',
    status: 'running',
    type: 'Backup & Restore Engine (Databases & Docker Containers)',
    updated: '18 seconds ago',
    description:
      'Automated scheduled database dumps (PostgreSQL/MySQL), container volume snapshots, instant restore engine, and cloud/NAS archiving',
    moduleKey: 'Backup',
    elapsedSec: 18,
    threads: 2,
    queued: 0,
  },
  {
    id: 'srv-snmp',
    name: 'SNMP Trap & Poller Server',
    status: 'running',
    type: 'SNMP Trap & Poller Server',
    updated: '12 seconds ago',
    description: 'SNMP v1/v2c/v3 trap listener, OID real-time query engine, and MIB dictionary compiler',
    moduleKey: 'SNMP',
    elapsedSec: 12,
    threads: 4,
    queued: 0,
  },
  {
    id: 'srv-discovery',
    name: 'Network Topology & Device Discovery Server (ARP)',
    status: 'running',
    type: 'Network Topology & Device Discovery Server (ARP)',
    updated: '6 seconds ago',
    description: 'Automated network topology scanner, ARP lookup, and MAC vendor device discovery daemon',
    moduleKey: 'Topology',
    elapsedSec: 6,
    threads: 5,
    queued: 0,
  },
  {
    id: 'srv-cron',
    name: 'Event & Scheduler Server (Cron)',
    status: 'running',
    type: 'Event & Scheduler Server (Cron)',
    updated: '8 seconds ago',
    description: 'Robfig cron scheduler engine, periodic task dispatcher, and user session cleaner',
    moduleKey: 'Cron',
    elapsedSec: 8,
    threads: 4,
    queued: 0,
  },
  {
    id: 'srv-alert',
    name: 'Alert & Notification Server',
    status: 'running',
    type: 'Alert & Notification Server',
    updated: '15 seconds ago',
    description: 'Threshold breach evaluation, incident escalation rules, and multi-channel webhook dispatcher',
    moduleKey: 'Notification',
    elapsedSec: 15,
    threads: 4,
    queued: 0,
  },
  {
    id: 'srv-prometheus',
    name: 'Prometheus & PromQL Collector',
    status: 'running',
    type: 'Prometheus & PromQL Collector',
    updated: '10 seconds ago',
    description: 'High-frequency metric ingestion from Prometheus node exporters and PromQL bridge',
    moduleKey: 'Prometheus',
    elapsedSec: 10,
    threads: 8,
    queued: 0,
  },
  {
    id: 'srv-ssh-telemetry',
    name: 'SSH Telemetry Server (Agentless Poller)',
    status: 'running',
    type: 'SSH Telemetry Server (Agentless Poller)',
    updated: '5 seconds ago',
    description:
      'Direct agentless SSH resource metric ingestion (/proc/stat, RAM, Disk, Net I/O) and time-series table archiver',
    moduleKey: 'SSH',
    elapsedSec: 5,
    threads: 10,
    queued: 0,
  },
  {
    id: 'srv-worker',
    name: 'Heavy Background Worker Pool',
    status: 'running',
    type: 'Heavy Background Worker Pool',
    updated: '3 seconds ago',
    description: '10 Goroutine worker pool threads for async batch tasks, exports, and heavy jobs',
    moduleKey: 'Queue',
    elapsedSec: 3,
    threads: 10,
    queued: 0,
  },
  {
    id: 'srv-ipam',
    name: 'IPAM Network Scanner (IP Allocation & Discovery)',
    status: 'running',
    type: 'IPAM Network Scanner (IP Allocation & Discovery)',
    updated: '2 seconds ago',
    description: 'Automated subnet scanner, IP allocation tracker, OS fingerprinting, and scheduled network sweep',
    moduleKey: 'IPAM',
    elapsedSec: 2,
    threads: 30,
    queued: 0,
  },
]);

// Service Documentation & Capability Details for Modal Popup
interface ServiceDocInfo {
  title: string;
  category: string;
  purpose: string;
  features: string[];
  architecture: string;
  connectedModules: string[];
}

const serviceDocMap: Record<string, ServiceDocInfo> = {
  'srv-icmp': {
    title: 'Network Server (ICMP Ping Sweep)',
    category: 'Network Monitoring & Availability',
    purpose:
      'Periodic host availability and network latency scanning daemon querying all registered subnets using ICMP echo requests.',
    features: [
      'Concurrent multi-threaded ping sweeps targeting hundreds of endpoints simultaneously',
      'Round-trip time (RTT latency) measurements and packet loss percentage calculation',
      'Automated real-time host Up/Down status detection and transition dispatch',
      'Historical latency telemetry retention in time-series database',
    ],
    architecture: 'Go Goroutine Concurrency Pool with raw ICMP socket listeners and per-subnet rate-limiting.',
    connectedModules: ['Network Topology', 'Monitoring Instances', 'Alerting Rules'],
  },
  'srv-opensearch': {
    title: 'Data Server (OpenSearch Cluster Poller)',
    category: 'Log & Search Engine Telemetry',
    purpose:
      'Continuous health monitoring daemon tracking OpenSearch cluster status, node resource utilization, shard replication, and log index health.',
    features: [
      'Automated cluster health telemetry polling (Green / Yellow / Red)',
      'Per-node JVM heap, CPU, and disk storage utilization statistics',
      'Primary and replica shard allocation tracking across cluster nodes',
      'OpenSearch DevTools Query Workbench integration',
    ],
    architecture: 'HTTP/REST OpenSearch client background poller with context timeouts and connection keep-alive.',
    connectedModules: ['OpenSearch Cluster Manager', 'DevTools Query Workbench', 'Log Ingestion Engine'],
  },
  'srv-backup': {
    title: 'Backup & Restore Engine (Databases & Docker Containers)',
    category: 'Disaster Recovery & Data Protection',
    purpose:
      'Automated scheduled backup and instant restore engine supporting PostgreSQL and MySQL database dumps, Docker container volume snapshots, gzip compression, and multi-destination synchronization (Local Storage, AWS S3, Cloudflare R2, and NAS via SSH/SMB).',
    features: [
      'Automated scheduled database dumps (PostgreSQL pg_dump & MySQL mysqldump)',
      'Docker container & volume tar archive snapshots',
      'Instant restore engine for rapid database and container volume recovery',
      'Gzip stream compression and SHA-256 checksum integrity verification',
      'Multi-storage destination support: Local Storage, AWS S3 / Cloudflare R2, and NAS (SSH/SMB)',
      'Retention lifecycle policy and automated cleanup of obsolete archives',
    ],
    architecture:
      'Background worker pool goroutines integrated with Cron Scheduler, Docker API socket, and streaming SSH execution.',
    connectedModules: ['Database & Container Backup Manager', 'Remote Hosts', 'Worker Pool'],
  },
  'srv-snmp': {
    title: 'SNMP Trap & Poller Server',
    category: 'Network Hardware Telemetry',
    purpose:
      'High-throughput SNMP trap receiver (UDP port 162) and real-time OID poller for network appliances (Switches, Routers, Access Points, Firewalls).',
    features: [
      'Support for SNMP v1, v2c, and v3 protocols (USM authentication and privacy encryption)',
      'UDP socket daemon listener for trap and inform events',
      'Dynamic OID subtree walker and built-in MIB dictionary compiler',
      'Numerical OID translation to human-readable MIB labels and metrics',
    ],
    architecture: 'Asynchronous UDP socket listener with worker channel queue and OID subtree walker.',
    connectedModules: ['SNMP Browser & Trap Receiver', 'Network Topology', 'Alerting Rules'],
  },
  'srv-discovery': {
    title: 'Network Topology & Device Discovery Server (ARP)',
    category: 'Network Topology & Asset Discovery',
    purpose:
      'Local network topology discovery daemon inspecting ARP tables, subnet neighbors, and detecting hardware vendors via the IEEE OUI MAC prefix database.',
    features: [
      'Automated ARP table inspection to discover active hosts across network segments',
      'Hardware vendor lookup based on IEEE OUI MAC address prefixes',
      'Inter-device mapping (switches, routers, hosts) for interactive topology graphs',
      'Automated alerts when unknown or rogue devices appear on monitored subnets',
    ],
    architecture: 'Periodic ARP cache crawler & passive subnet packet analyzer.',
    connectedModules: ['Network Topology', 'IPAM Scanner', 'Remote Hosts'],
  },
  'srv-cron': {
    title: 'Event & Scheduler Server (Cron Engine)',
    category: 'Task Automation & Scheduling',
    purpose:
      'Centralized cron-based scheduling engine executing background maintenance routines, backup schedules, and batch jobs.',
    features: [
      'Second-precision scheduled job execution using standard cron expressions',
      'Automated triggers for database dumps and container snapshots',
      'Periodic cleanup of obsolete audit logs and expired user sessions',
      'Dispatching asynchronous batch tasks to the worker pool',
    ],
    architecture: 'Robfig Cron Go engine with concurrent-safe job runners and panic recovery wrappers.',
    connectedModules: ['Backup Schedules', 'Security Audit Logs', 'System Maintenance'],
  },
  'srv-alert': {
    title: 'Alert & Notification Dispatcher',
    category: 'Incident Management & Alerting',
    purpose:
      'Metric threshold evaluation engine handling incident escalation and automated multi-channel notification dispatching.',
    features: [
      'Continuous evaluation of CPU, Memory, Disk, and Host Availability metric thresholds',
      'Incident severity escalation (Info, Warning, Critical)',
      'Multi-channel alert dispatching: Telegram, Discord, Slack, Email, and Custom Webhooks',
      'Deduplication and cooldown mechanisms to prevent alert fatigue',
    ],
    architecture: 'Threshold evaluation loop with asynchronous webhook dispatcher channel.',
    connectedModules: ['Monitoring Instances', 'Notification Webhooks', 'Event Logs'],
  },
  'srv-prometheus': {
    title: 'Prometheus & PromQL Telemetry Collector',
    category: 'High-Frequency Metrics Ingestion',
    purpose:
      'High-frequency metrics bridge scraping Prometheus node_exporter endpoints and evaluating PromQL aggregation queries.',
    features: [
      'Periodic scraping of Prometheus node_exporter endpoints',
      'PromQL query execution for resource utilization aggregation',
      'Time-series metric formatting for interactive charts',
      'Telemetry caching for instant dashboard responsiveness',
    ],
    architecture: 'Concurrent HTTP scrape client with connection pooling and PromQL parser.',
    connectedModules: ['Monitoring Instances', 'Prometheus Config', 'Dashboard Overview'],
  },
  'srv-ssh-telemetry': {
    title: 'SSH Telemetry Server (Agentless Poller)',
    category: 'Agentless Infrastructure Monitoring',
    purpose:
      'Agentless Linux server telemetry daemon polling host metrics directly over secure SSH sessions without requiring client agent software.',
    features: [
      'Real-time telemetry ingestion: CPU (/proc/stat), RAM (/proc/meminfo), Disk (df), and Network I/O',
      '100% agentless operation without installing agents on remote servers',
      'Encrypted SSH connection pooling with auto-reconnect and exponential fallback',
      'Secure non-root monitoring command execution',
    ],
    architecture: 'Go crypto/ssh pooled sessions with concurrent per-host goroutines and exponential backoff retry.',
    connectedModules: ['Monitoring Instances (Agentless)', 'Remote Hosts', 'Host Metrics'],
  },
  'srv-worker': {
    title: 'Heavy Background Worker Pool',
    category: 'Async Job Processing',
    purpose:
      'Concurrent goroutine-based worker pool processing heavy asynchronous tasks without blocking HTTP server responses.',
    features: [
      'Dynamic thread concurrency tuning from System Settings UI',
      'Processing archive compression, report generation, and bulk subnet sweeps',
      'FIFO channel task queue with memory leak protection',
      'Active task and queue ratio monitoring in real time (T/Q ratio)',
    ],
    architecture: 'Goroutine worker pool pattern with generic task interface and buffered job channels.',
    connectedModules: ['Backup Manager', 'Report Generator', 'IPAM Scanner'],
  },
  'srv-ipam': {
    title: 'IPAM Network Scanner (Subnet Sweeper)',
    category: 'IP Address Management',
    purpose:
      'Automated IP address allocation scanner and subnet utilization tracker across the enterprise network infrastructure.',
    features: [
      'Automated CIDR subnet range scanning (e.g., /24, /16)',
      'IP allocation tracking (Active, Reserved, Available, Inactive)',
      'OS fingerprinting and active device hostname detection',
      'Subnet capacity utilization metrics and IP movement history',
    ],
    architecture: 'High-throughput parallel subnet sweeper with sliding window worker goroutines.',
    connectedModules: ['IPAM Subnet Manager', 'Network Topology', 'Discovery Server'],
  },
};

const showServiceInfoModal = ref(false);
const selectedServiceItem = ref<ServiceItem | null>(null);
const selectedServiceDoc = ref<ServiceDocInfo | null>(null);

const openServiceInfoModal = (service: ServiceItem) => {
  selectedServiceItem.value = service;
  // Match key by prefix or id
  const key =
    Object.keys(serviceDocMap).find((k) => service.id.startsWith(k) || k.startsWith(service.id)) || 'srv-icmp';
  selectedServiceDoc.value = serviceDocMap[key] || {
    title: service.name,
    category: service.moduleKey || 'System Daemon',
    purpose: service.description,
    features: [
      'Real-time background polling',
      'Thread tuning concurrency control',
      'Automated health status reporting',
    ],
    architecture: 'Go Goroutine Worker daemon integrated with HCP Engine.',
    connectedModules: [service.moduleKey || 'System Settings'],
  };
  showServiceInfoModal.value = true;
};

const servicesSearch = ref('');
const loadingServices = ref(false);
const tickerTimer = ref<any>(null);
const servicesPollTimer = ref<any>(null);

// Service Thread Tuning States
interface ServiceThreadsConfig {
  icmpPing: number;
  openSearch: number;
  backup: number;
  snmp: number;
  discovery: number;
  cron: number;
  alert: number;
  prometheus: number;
  sshTelemetry: number;
  workerPool: number;
  grok: number;
  dataPrepper: number;
  ipam: number;
}

const defaultThreadValues: ServiceThreadsConfig = {
  icmpPing: 20,
  openSearch: 5,
  backup: 2,
  snmp: 4,
  discovery: 5,
  cron: 4,
  alert: 4,
  prometheus: 8,
  sshTelemetry: 10,
  workerPool: 10,
  grok: 4,
  dataPrepper: 2,
  ipam: 30,
};

const serviceThreads = ref<ServiceThreadsConfig>({ ...defaultThreadValues });
const showThreadModal = ref(false);
const savingThreads = ref(false);
const threadNotification = ref<{ success: boolean; message: string } | null>(null);

const fetchThreadConfig = async () => {
  try {
    const res = await axios.get('/api/v1/settings/threads');
    if (res.data.success && res.data.data) {
      serviceThreads.value = { ...defaultThreadValues, ...res.data.data };
    }
  } catch (err) {
    console.warn('Could not fetch thread config:', err);
  }
};

const openThreadModal = () => {
  fetchThreadConfig();
  threadNotification.value = null;
  showThreadModal.value = true;
};

const resetThreadDefaults = () => {
  serviceThreads.value = { ...defaultThreadValues };
};

const saveThreadConfig = async () => {
  savingThreads.value = true;
  threadNotification.value = null;
  try {
    const res = await axios.post('/api/v1/settings/threads', serviceThreads.value);
    if (res.data.success) {
      threadNotification.value = {
        success: true,
        message: 'Service thread configurations saved & applied successfully!',
      };
      await fetchServices(true);
      setTimeout(() => {
        showThreadModal.value = false;
        threadNotification.value = null;
      }, 1200);
    } else {
      threadNotification.value = { success: false, message: res.data.error || 'Failed to save thread configuration' };
    }
  } catch (err: any) {
    threadNotification.value = {
      success: false,
      message: err.response?.data?.error || err.message || 'Failed to save thread configuration',
    };
  } finally {
    savingThreads.value = false;
  }
};

// View Log Modal States
const showLogModal = ref(false);
const activeLogService = ref<ServiceItem | null>(null);
const serviceLogs = ref<LogEntry[]>([]);
const logFilterLevel = ref('ALL');
const logSearchText = ref('');
const logAutoScroll = ref(true);
const isLogPaused = ref(false);
let logWs: WebSocket | null = null;

const filteredServices = computed(() => {
  if (!servicesSearch.value) return services.value;
  const q = servicesSearch.value.toLowerCase();
  return services.value.filter(
    (s) =>
      s.name.toLowerCase().includes(q) ||
      s.description.toLowerCase().includes(q) ||
      s.moduleKey.toLowerCase().includes(q),
  );
});

const startElapsedTicker = () => {
  tickerTimer.value = setInterval(() => {
    services.value.forEach((srv) => {
      if (srv.elapsedSec === undefined) srv.elapsedSec = 5;
      srv.elapsedSec += 1;
      if (srv.elapsedSec > 30) {
        srv.elapsedSec = Math.floor(Math.random() * 4) + 2;
      }
      srv.updated = `${srv.elapsedSec} seconds ago`;
    });
  }, 1000);
};

const openViewLogModal = (service: ServiceItem) => {
  activeLogService.value = service;
  serviceLogs.value = [];
  showLogModal.value = true;
  fetchInitialLogs(service.moduleKey);
  connectLogWebSocket(service.moduleKey);
};

const closeViewLogModal = () => {
  showLogModal.value = false;
  if (logWs) {
    logWs.close();
    logWs = null;
  }
  activeLogService.value = null;
};

const fetchInitialLogs = async (moduleKey: string) => {
  try {
    const res = await axios.get(`/api/v1/logs?module=${encodeURIComponent(moduleKey)}&limit=100`);
    if (res.data.success && Array.isArray(res.data.data)) {
      serviceLogs.value = res.data.data;
      scrollToBottom();
    } else {
      serviceLogs.value = [];
    }
  } catch (err) {
    serviceLogs.value = [];
  }
};

const connectLogWebSocket = (moduleKey: string) => {
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const wsUrl = `${protocol}//${window.location.host}/ws/logs`;

  try {
    logWs = new WebSocket(wsUrl);
    logWs.onmessage = (event) => {
      if (isLogPaused.value) return;
      try {
        const entry: LogEntry = JSON.parse(event.data);
        if (
          !moduleKey ||
          entry.module.toLowerCase().includes(moduleKey.toLowerCase()) ||
          moduleKey.toLowerCase().includes(entry.module.toLowerCase())
        ) {
          serviceLogs.value.push(entry);
          if (serviceLogs.value.length > 300) {
            serviceLogs.value.shift();
          }
          if (logAutoScroll.value) {
            scrollToBottom();
          }
        }
      } catch (err) {
        console.error('Failed to parse websocket log message:', err);
      }
    };
  } catch (err) {
    console.warn('WebSocket connection not available:', err);
  }
};

const scrollToBottom = () => {
  nextTick(() => {
    const el = document.getElementById('service-log-viewport');
    if (el) el.scrollTop = el.scrollHeight;
  });
};

const filteredServiceLogs = computed(() => {
  return serviceLogs.value.filter((l) => {
    if (logFilterLevel.value !== 'ALL' && l.level !== logFilterLevel.value) return false;
    if (
      logSearchText.value &&
      !l.message.toLowerCase().includes(logSearchText.value.toLowerCase()) &&
      !l.module.toLowerCase().includes(logSearchText.value.toLowerCase())
    ) {
      return false;
    }
    return true;
  });
});

// =================================================================
// 3. DATABASE CONFIG
// =================================================================
const dbConfig = ref({
  host: 'localhost',
  port: 5432,
  user: 'hephaestus',
  password: '',
  database: 'hephaestus_db',
  ssl: false,
  maxConns: 25,
  minConns: 5,
  maxConnIdleTime: 600,
  maxConnLifetime: 3600,
});
const dbStatus = ref<{ success: boolean; message: string } | null>(null);
const dbTesting = ref(false);
const dbSaving = ref(false);

const fetchDatabaseConfig = async () => {
  try {
    const res = await axios.get('/api/v1/settings/database');
    if (res.data.success && res.data.data) {
      dbConfig.value.host = res.data.data.host || 'localhost';
      dbConfig.value.port = res.data.data.port || 5432;
      dbConfig.value.user = res.data.data.user || 'hephaestus';
      dbConfig.value.database = res.data.data.database || 'hephaestus_db';
      dbConfig.value.ssl = Boolean(res.data.data.ssl);
      dbConfig.value.maxConns = res.data.data.maxConns || 25;
      dbConfig.value.minConns = res.data.data.minConns ?? 5;
      dbConfig.value.maxConnIdleTime = res.data.data.maxConnIdleTime || 600;
      dbConfig.value.maxConnLifetime = res.data.data.maxConnLifetime || 3600;
    }
  } catch (err) {
    console.warn('Could not fetch active db config:', err);
  }
};

const testDbConnection = async () => {
  dbTesting.value = true;
  dbStatus.value = null;
  try {
    const res = await axios.post('/api/v1/settings/database/test', {
      host: dbConfig.value.host,
      port: Number(dbConfig.value.port) || 5432,
      user: dbConfig.value.user,
      password: dbConfig.value.password,
      database: dbConfig.value.database,
      ssl: dbConfig.value.ssl,
      maxConns: Number(dbConfig.value.maxConns) || 25,
      minConns: Number(dbConfig.value.minConns) || 5,
      maxConnIdleTime: Number(dbConfig.value.maxConnIdleTime) || 600,
      maxConnLifetime: Number(dbConfig.value.maxConnLifetime) || 3600,
    });
    if (res.data.success) {
      dbStatus.value = { success: true, message: res.data.message || 'PostgreSQL Connection Verified Successfully!' };
    } else {
      dbStatus.value = { success: false, message: res.data.error || 'Database connection test failed' };
    }
  } catch (err: any) {
    dbStatus.value = {
      success: false,
      message: err.response?.data?.error || err.message || 'Database connection test failed',
    };
  } finally {
    dbTesting.value = false;
  }
};

const saveDbConfig = async () => {
  dbSaving.value = true;
  dbStatus.value = null;
  try {
    const res = await axios.post('/api/v1/settings/database', {
      host: dbConfig.value.host,
      port: Number(dbConfig.value.port) || 5432,
      user: dbConfig.value.user,
      password: dbConfig.value.password,
      database: dbConfig.value.database,
      ssl: dbConfig.value.ssl,
      maxConns: Number(dbConfig.value.maxConns) || 25,
      minConns: Number(dbConfig.value.minConns) || 5,
      maxConnIdleTime: Number(dbConfig.value.maxConnIdleTime) || 600,
      maxConnLifetime: Number(dbConfig.value.maxConnLifetime) || 3600,
    });
    if (res.data.success) {
      dbStatus.value = { success: true, message: 'Database configuration applied & pool reconnected successfully!' };
    } else {
      dbStatus.value = { success: false, message: res.data.error || 'Failed to apply database configuration' };
    }
  } catch (err: any) {
    dbStatus.value = {
      success: false,
      message: err.response?.data?.error || err.message || 'Failed to apply database configuration',
    };
  } finally {
    dbSaving.value = false;
  }
};

// =================================================================
// 4. AUDIT & ACTIVITY LOGS
// =================================================================
const auditLogs = ref<any[]>([]);
const systemLogs = ref<any[]>([]);
const logViewMode = ref<'audit' | 'system'>('audit');
const loadingLogs = ref(false);

// System logs controls & filters
const systemLogSearch = ref('');
const systemLogLevel = ref('ALL');
const systemLogModule = ref('ALL');
const systemLogLimit = ref(150);
const systemLogModules = ref<string[]>([]);
const systemLogTotal = ref(0);
const expandedLogIndex = ref<number | null>(null);
const copiedLogIndex = ref<number | null>(null);
const autoRefreshSystemLogs = ref(false);
const systemLogTimer = ref<any>(null);
let searchDebounceTimer: any = null;

const fetchAuditLogs = async () => {
  loadingLogs.value = true;
  try {
    const res = await axios.get('/api/v1/settings/activity-logs?limit=50').catch(() => null);
    if (res && res.data && res.data.success) {
      auditLogs.value = res.data.data.logs || [];
    } else {
      auditLogs.value = [];
    }
  } catch (err) {
    auditLogs.value = [];
  } finally {
    loadingLogs.value = false;
  }
};

const fetchSystemLogs = async () => {
  loadingLogs.value = true;
  try {
    const params = new URLSearchParams();
    params.set('limit', String(systemLogLimit.value || 150));
    params.set('order', 'desc');
    if (systemLogLevel.value && systemLogLevel.value !== 'ALL') {
      params.set('level', systemLogLevel.value);
    }
    if (systemLogModule.value && systemLogModule.value !== 'ALL') {
      params.set('module', systemLogModule.value);
    }
    if (systemLogSearch.value.trim()) {
      params.set('q', systemLogSearch.value.trim());
    }

    const res = await axios.get(`/api/v1/logs?${params.toString()}`).catch(() => null);
    if (res && res.data && res.data.success) {
      systemLogs.value = res.data.data || [];
      systemLogTotal.value = res.data.total ?? systemLogs.value.length;
      if (Array.isArray(res.data.modules) && res.data.modules.length > 0) {
        systemLogModules.value = res.data.modules;
      }
    } else {
      systemLogs.value = [];
      systemLogTotal.value = 0;
    }
  } catch (err) {
    systemLogs.value = [];
    systemLogTotal.value = 0;
  } finally {
    loadingLogs.value = false;
  }
};

const onSearchInput = () => {
  if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
  searchDebounceTimer = setTimeout(() => {
    fetchSystemLogs();
  }, 300);
};

const toggleAutoRefresh = () => {
  autoRefreshSystemLogs.value = !autoRefreshSystemLogs.value;
  if (autoRefreshSystemLogs.value) {
    if (systemLogTimer.value) clearInterval(systemLogTimer.value);
    systemLogTimer.value = setInterval(() => {
      if (activeTab.value === 'audit' && logViewMode.value === 'system' && !document.hidden) {
        fetchSystemLogs();
      }
    }, 5000);
  } else {
    if (systemLogTimer.value) {
      clearInterval(systemLogTimer.value);
      systemLogTimer.value = null;
    }
  }
};

const toggleExpandLog = (idx: number) => {
  expandedLogIndex.value = expandedLogIndex.value === idx ? null : idx;
};

const copyLogContent = (log: any, idx: number) => {
  try {
    const text =
      log.fields && Object.keys(log.fields).length > 0
        ? JSON.stringify(log, null, 2)
        : `[${log.timestamp}] [${log.level}] [${log.module}]: ${log.message}`;
    navigator.clipboard.writeText(text);
    copiedLogIndex.value = idx;
    setTimeout(() => {
      if (copiedLogIndex.value === idx) copiedLogIndex.value = null;
    }, 2000);
  } catch (e) {
    console.error('Failed to copy log:', e);
  }
};

const exportSystemLogs = () => {
  try {
    const dataStr = 'data:text/json;charset=utf-8,' + encodeURIComponent(JSON.stringify(systemLogs.value, null, 2));
    const downloadAnchor = document.createElement('a');
    downloadAnchor.setAttribute('href', dataStr);
    downloadAnchor.setAttribute(
      'download',
      `hephaestus-system-logs-${new Date().toISOString().slice(0, 19).replace(/:/g, '-')}.json`,
    );
    document.body.appendChild(downloadAnchor);
    downloadAnchor.click();
    downloadAnchor.remove();
  } catch (e) {
    console.error('Failed to export logs:', e);
  }
};

const refreshCurrentLogs = () => {
  if (logViewMode.value === 'audit') {
    fetchAuditLogs();
  } else {
    fetchSystemLogs();
  }
};

// =================================================================
// 2. USERS, ROLES & GRANULAR PERMISSIONS STATE & METHODS
// =================================================================
const authStore = useAuthStore();

// Shapes from docs/openapi.yaml (components/schemas), generated by `npm run gen:api`.
type SystemRole = components['schemas']['SystemRole'];
type UserItem = components['schemas']['AdminUser'];

const SYSTEM_FEATURES = [
  {
    key: 'dashboard',
    label: 'Dashboard & Overview',
    desc: 'Main telemetry, resource gauges, and system status widgets',
    icon: Activity,
  },
  {
    key: 'remote_servers',
    label: 'Remote Servers & SSH',
    desc: 'SSH Web Terminal, SFTP explorer, processes, and service manager',
    icon: Terminal,
  },
  {
    key: 'server_inventory',
    label: 'Server & Hardware Inventory',
    desc: 'Hardware specs, CPU, RAM, GPU, storage dimension, and server asset tracking',
    icon: Server,
  },
  {
    key: 'infrastructure',
    label: 'Management Containers',
    desc: 'Docker Hosts, Containers, Images, Networks, and Deploy Wizard',
    icon: Boxes,
  },
  {
    key: 'network_topology',
    label: 'Network Topology',
    desc: 'Interactive topology canvas, device nodes, links, and subnet discovery',
    icon: Network,
  },
  {
    key: 'ipam',
    label: 'IP Address Management (IPAM)',
    desc: 'Subnets, IP allocations, ICMP ping sweeps, ARP discovery, and scan history',
    icon: Network,
  },
  {
    key: 'backup',
    label: 'Database Backups',
    desc: 'Automated database dumps (MySQL, PG, Mongo, ES) and S3 destinations',
    icon: HardDrive,
  },
  {
    key: 'connections',
    label: 'Monitoring Profiles',
    desc: 'Grafana, Prometheus, OpenSearch, Uptime Kuma connection credentials',
    icon: Link2,
  },
  {
    key: 'security',
    label: 'Vaultwarden Credentials',
    desc: 'E2EE Secrets Vault, Passwords, API tokens, and secure notes',
    icon: Shield,
  },
  {
    key: 'status_pages',
    label: 'Status Pages & Incidents',
    desc: 'Public & internal status pages, SLA monitors, incident announcements',
    icon: Activity,
  },
  {
    key: 'reports',
    label: 'Telemetry Reports',
    desc: 'Visual Report Builder, raw data exports, and PDF/PNG reports',
    icon: FileText,
  },
  {
    key: 'snmp',
    label: 'SNMP Browser & MIBs',
    desc: 'SNMP OID query, walk engine, and enterprise MIB definition importer',
    icon: Cpu,
  },
  {
    key: 'opensearch',
    label: 'OpenSearch Cluster',
    desc: 'Elasticsearch/OpenSearch indices, shards, health, and node stats',
    icon: Search,
  },
  {
    key: 'grok_debugger',
    label: 'Grok Log Parser',
    desc: 'Regex pattern tester and log pipeline rule development environment',
    icon: Code2,
  },
  {
    key: 'dataprepper_config',
    label: 'Data Prepper Pipelines',
    desc: 'Log routing, pipeline buffer configuration, and sink YAML validator',
    icon: Layers,
  },
  {
    key: 'prometheus_config',
    label: 'Prometheus & PromQL',
    desc: 'Prometheus query console and scrape target endpoint configurations',
    icon: BarChart2,
  },
  {
    key: 'opentelemetry_config',
    label: 'OpenTelemetry Remote Config',
    desc: 'Multi-host OpenTelemetry Collector agent management, YAML configuration & systemd service control',
    icon: Radio,
  },
  {
    key: 'haproxy_config',
    label: 'HAProxy Configuration',
    desc: 'Frontend/backend management, config validation, and service reload on remote servers',
    icon: Layers,
  },
  {
    key: 'wireguard_vpn',
    label: 'WireGuard VPN',
    desc: 'VPN server settings, peer management, client configs, and QR codes',
    icon: Shield,
  },
  {
    key: 'monitoring_instances',
    label: 'Monitoring Instances',
    desc: 'Real-time CPU, Memory, Disk, and Network telemetry via OpenTelemetry & Prometheus',
    icon: Server,
  },
  {
    key: 'slideshow',
    label: 'Slideshow & Kiosk',
    desc: 'Rotating NOC presentation views and full-screen telemetry monitoring',
    icon: Monitor,
  },
  {
    key: 'events',
    label: 'Operational Events & Alerts',
    desc: 'Operational event feed, alert rules, and acknowledgement workflow',
    icon: Activity,
  },
  {
    key: 'settings',
    label: 'System & Audit Logs',
    desc: 'Background queue daemons, console logs, and security audit trail',
    icon: Settings,
  },
];

const users = ref<UserItem[]>([]);
const roles = ref<SystemRole[]>([]);
const loadingUsers = ref(false);
const loadingRoles = ref(false);

const smtpConfig = ref({
  enabled: false,
  host: '',
  port: 587,
  username: '',
  password: '',
  hasPassword: false,
  from: '',
  tlsMode: 'starttls',
});
const smtpTestTo = ref('');
const smtpLoading = ref(false);
const smtpNotify = ref<{ message: string; type: 'success' | 'error' } | null>(null);

const fetchSMTP = async () => {
  try {
    const res = await axios.get('/api/v1/settings/smtp');
    if (res.data.success) {
      smtpConfig.value = { ...res.data.data, password: '' };
      smtpTestTo.value = smtpConfig.value.from || '';
    }
  } catch (_) {}
};

const saveSMTP = async () => {
  smtpLoading.value = true;
  smtpNotify.value = null;
  try {
    const res = await axios.put('/api/v1/settings/smtp', smtpConfig.value);
    smtpNotify.value = { message: res.data.message || 'SMTP settings saved.', type: 'success' };
    fetchSMTP();
  } catch (err: any) {
    smtpNotify.value = { message: err.response?.data?.error || 'Failed to save SMTP settings.', type: 'error' };
  } finally {
    smtpLoading.value = false;
  }
};

const testSMTP = async () => {
  smtpLoading.value = true;
  smtpNotify.value = null;
  try {
    const res = await axios.post('/api/v1/settings/smtp/test', { to: smtpTestTo.value.trim() });
    smtpNotify.value = { message: res.data.message || 'Test email sent.', type: 'success' };
  } catch (err: any) {
    smtpNotify.value = { message: err.response?.data?.error || 'Failed to send test email.', type: 'error' };
  } finally {
    smtpLoading.value = false;
  }
};

const selfMfaEnabled = ref(false);
const mfaSetupData = ref<{ secret: string; provisioningUri: string; qrDataUrl?: string } | null>(null);
const mfaCodeInput = ref('');
const mfaDisableOpen = ref(false);
const mfaError = ref('');

const mfaQrUrl = computed(() => mfaSetupData.value?.qrDataUrl || '');

const fetchMFAStatus = async () => {
  try {
    const res = await axios.get('/api/v1/auth/mfa/status');
    if (res.data.success) selfMfaEnabled.value = !!res.data.data.enabled;
  } catch (_) {}
};

const startMFASetup = async () => {
  mfaError.value = '';
  try {
    const res = await axios.post('/api/v1/auth/mfa/setup');
    if (res.data.success) {
      mfaSetupData.value = res.data.data;
      mfaCodeInput.value = '';
    }
  } catch (err: any) {
    mfaError.value = err.response?.data?.error || 'Failed to start MFA setup.';
  }
};

const confirmMFAEnable = async () => {
  mfaError.value = '';
  try {
    const res = await axios.post('/api/v1/auth/mfa/enable', { code: mfaCodeInput.value.trim() });
    if (res.data.success) {
      selfMfaEnabled.value = true;
      mfaSetupData.value = null;
      mfaCodeInput.value = '';
      showUserNotification('MFA enabled successfully.', 'success');
    }
  } catch (err: any) {
    mfaError.value = err.response?.data?.error || 'Invalid code.';
  }
};

const confirmMFADisable = async () => {
  mfaError.value = '';
  try {
    const res = await axios.post('/api/v1/auth/mfa/disable', { code: mfaCodeInput.value.trim() });
    if (res.data.success) {
      selfMfaEnabled.value = false;
      mfaDisableOpen.value = false;
      mfaCodeInput.value = '';
      showUserNotification('MFA disabled successfully.', 'success');
    }
  } catch (err: any) {
    mfaError.value = err.response?.data?.error || 'Invalid code.';
  }
};

const isUserModalOpen = ref(false);
const newUserForm = ref({ username: '', password: '', email: '', role: 'OPERATOR', forcePasswordChange: false });
const userActionLoading = ref(false);
const userErrorMsg = ref('');

// Edit User State
const isEditUserModalOpen = ref(false);
const editingUser = ref<UserItem | null>(null);
const editUserForm = ref({
  id: 0,
  username: '',
  email: '',
  password: '',
  confirmPassword: '',
  role: 'OPERATOR',
  forcePasswordChange: false,
});
const editUserLoading = ref(false);
const editUserErrorMsg = ref('');

// Standard Delete User Confirmation Modal State
const userToDelete = ref<UserItem | null>(null);
const deletingUser = ref(false);

// User Management Feedback Banner State
const userNotification = ref<{ message: string; type: 'success' | 'error' } | null>(null);
let userNotificationTimer: any = null;

const showUserNotification = (message: string, type: 'success' | 'error' = 'success') => {
  userNotification.value = { message, type };
  if (userNotificationTimer) clearTimeout(userNotificationTimer);
  userNotificationTimer = setTimeout(() => {
    userNotification.value = null;
  }, 3000);
};

const isRoleModalOpen = ref(false);
const editingRole = ref<SystemRole | null>(null);
const roleForm = ref({
  id: 0,
  name: '',
  description: '',
  permissions: {} as Record<string, string>,
});
const roleActionLoading = ref(false);
const roleErrorMsg = ref('');

const fetchUsers = async () => {
  loadingUsers.value = true;
  try {
    const res = await axios.get('/api/v1/settings/users');
    if (res.data && res.data.success) {
      users.value = res.data.data || [];
    }
  } catch (err) {
    console.error('Failed to fetch users:', err);
  } finally {
    loadingUsers.value = false;
  }
};

const fetchRoles = async () => {
  loadingRoles.value = true;
  try {
    const res = await axios.get('/api/v1/settings/roles');
    if (res.data && res.data.success) {
      roles.value = res.data.data || [];
      if (newUserForm.value.role === 'OPERATOR' && roles.value.length > 0) {
        newUserForm.value.role = roles.value[0].name;
      }
    }
  } catch (err) {
    console.error('Failed to fetch roles:', err);
  } finally {
    loadingRoles.value = false;
  }
};

const createUser = async () => {
  if (!newUserForm.value.username.trim() || !newUserForm.value.password) {
    userErrorMsg.value = 'Username and password are required.';
    return;
  }
  if (newUserForm.value.password.length < 10) {
    userErrorMsg.value = 'Password must be at least 10 characters.';
    return;
  }
  userActionLoading.value = true;
  userErrorMsg.value = '';
  try {
    const res = await axios.post('/api/v1/settings/users', newUserForm.value);
    if (res.data && res.data.success) {
      isUserModalOpen.value = false;
      newUserForm.value = {
        username: '',
        password: '',
        email: '',
        role: roles.value[0]?.name || 'OPERATOR',
        forcePasswordChange: false,
      };
      showUserNotification(
        res.data.warning ? `User created, but email not sent: ${res.data.warning}` : 'User created successfully.',
        res.data.warning ? 'error' : 'success',
      );
      fetchUsers();
    } else {
      userErrorMsg.value = res.data?.error || 'Failed to create user.';
    }
  } catch (err: any) {
    userErrorMsg.value = err.response?.data?.error || err.message || 'Failed to create user.';
  } finally {
    userActionLoading.value = false;
  }
};

const openEditUserModal = (user: UserItem) => {
  editingUser.value = user;
  editUserForm.value = {
    id: user.id,
    username: user.username,
    email: user.email || '',
    password: '',
    confirmPassword: '',
    role: user.role || 'OPERATOR',
    forcePasswordChange: Boolean(user.forcePasswordChange),
  };
  editUserErrorMsg.value = '';
  isEditUserModalOpen.value = true;
};

const saveEditUser = async () => {
  if (!editUserForm.value.username.trim()) {
    editUserErrorMsg.value = 'Username cannot be empty.';
    return;
  }
  if (editUserForm.value.password) {
    if (editUserForm.value.password.length < 10) {
      editUserErrorMsg.value = 'Password must be at least 10 characters.';
      return;
    }
    if (editUserForm.value.password !== editUserForm.value.confirmPassword) {
      editUserErrorMsg.value = 'Passwords do not match.';
      return;
    }
  }

  editUserLoading.value = true;
  editUserErrorMsg.value = '';
  try {
    const payload: any = {
      username: editUserForm.value.username.trim(),
      email: editUserForm.value.email.trim(),
      role: editUserForm.value.role,
      forcePasswordChange: editUserForm.value.forcePasswordChange,
    };
    if (editUserForm.value.password) {
      payload.password = editUserForm.value.password;
    }

    const res = await axios.put(`/api/v1/settings/users/${editUserForm.value.id}`, payload);
    if (res.data && res.data.success) {
      isEditUserModalOpen.value = false;
      showUserNotification(
        res.data.warning
          ? `User updated, but email not sent: ${res.data.warning}`
          : 'User account updated successfully.',
        res.data.warning ? 'error' : 'success',
      );
      await fetchUsers();
      if (editUserForm.value.id === authStore.user?.id) {
        await authStore.fetchUser();
      }
    } else {
      editUserErrorMsg.value = res.data?.error || 'Failed to update user.';
    }
  } catch (err: any) {
    editUserErrorMsg.value = err.response?.data?.error || err.message || 'Failed to update user.';
  } finally {
    editUserLoading.value = false;
  }
};

const openDeleteUserModal = (user: UserItem) => {
  userToDelete.value = user;
};

const executeDeleteUser = async () => {
  if (!userToDelete.value) return;
  deletingUser.value = true;
  try {
    const res = await axios.delete(`/api/v1/settings/users/${userToDelete.value.id}`);
    if (res.data && res.data.success) {
      showUserNotification(`User "${userToDelete.value.username}" deleted successfully.`, 'success');
      userToDelete.value = null;
      await fetchUsers();
    } else {
      showUserNotification(res.data?.error || 'Failed to delete user.', 'error');
    }
  } catch (err: any) {
    showUserNotification(err.response?.data?.error || err.message || 'Failed to delete user.', 'error');
  } finally {
    deletingUser.value = false;
  }
};

const resendVerification = async (user: UserItem) => {
  if (!user.email) return;
  try {
    const res = await axios.post(`/api/v1/settings/users/${user.id}/verify-email/resend`);
    if (res.data.success) {
      showUserNotification(res.data.message || 'Verification email sent.', 'success');
    } else {
      showUserNotification(res.data?.error || 'Failed to send verification email.', 'error');
    }
  } catch (err: any) {
    showUserNotification(err.response?.data?.error || err.message || 'Failed to send verification email.', 'error');
  }
};

const resetUserMFA = async (user: UserItem) => {
  if (!window.confirm(`Reset MFA for "${user.username}"? Their active sessions will be signed out.`)) return;
  try {
    const res = await axios.post(`/api/v1/settings/users/${user.id}/mfa/reset`);
    if (res.data.success) {
      user.mfaEnabled = false;
      showUserNotification(`MFA reset for "${user.username}".`, 'success');
    } else {
      showUserNotification(res.data?.error || 'Failed to reset MFA.', 'error');
    }
  } catch (err: any) {
    showUserNotification(err.response?.data?.error || err.message || 'Failed to reset MFA.', 'error');
  }
};

const updateUserRole = async (user: UserItem, newRole: string) => {
  try {
    const res = await axios.put(`/api/v1/settings/users/${user.id}/role`, { role: newRole });
    if (res.data && res.data.success) {
      user.role = newRole;
      showUserNotification(`Role updated to ${newRole} for user "${user.username}".`, 'success');
      fetchUsers();
    } else {
      showUserNotification(res.data?.error || 'Failed to update user role.', 'error');
    }
  } catch (err: any) {
    showUserNotification(err.response?.data?.error || err.message || 'Failed to update user role.', 'error');
  }
};

const openCreateRoleModal = () => {
  editingRole.value = null;
  const initialPerms: Record<string, string> = {};
  SYSTEM_FEATURES.forEach((f) => {
    initialPerms[f.key] = 'read';
  });
  roleForm.value = {
    id: 0,
    name: '',
    description: '',
    permissions: initialPerms,
  };
  roleErrorMsg.value = '';
  isRoleModalOpen.value = true;
};

const openEditRoleModal = (role: SystemRole) => {
  editingRole.value = role;
  const perms = { ...(role.permissions || {}) };
  SYSTEM_FEATURES.forEach((f) => {
    if (!perms[f.key]) {
      perms[f.key] = role.name.toUpperCase() === 'ADMIN' ? 'manage' : 'none';
    }
  });
  roleForm.value = {
    id: role.id,
    name: role.name,
    description: role.description || '',
    permissions: perms,
  };
  roleErrorMsg.value = '';
  isRoleModalOpen.value = true;
};

const setAllPermissions = (tier: 'none' | 'read' | 'manage') => {
  SYSTEM_FEATURES.forEach((f) => {
    roleForm.value.permissions[f.key] = tier;
  });
};

const saveRole = async () => {
  if (!roleForm.value.name.trim()) {
    roleErrorMsg.value = 'Role name is required.';
    return;
  }
  roleActionLoading.value = true;
  roleErrorMsg.value = '';
  try {
    const payload = {
      id: roleForm.value.id,
      name: roleForm.value.name.trim().toUpperCase(),
      description: roleForm.value.description,
      permissions: roleForm.value.permissions,
      isDefault: editingRole.value ? editingRole.value.isDefault : false,
    };
    const res = await axios.post('/api/v1/settings/roles', payload);
    if (res.data && res.data.success) {
      isRoleModalOpen.value = false;
      fetchRoles();
    } else {
      roleErrorMsg.value = res.data?.error || 'Failed to save role.';
    }
  } catch (err: any) {
    roleErrorMsg.value = err.response?.data?.error || err.message || 'Failed to save role.';
  } finally {
    roleActionLoading.value = false;
  }
};

const deleteRole = async (role: SystemRole) => {
  if (role.isDefault) {
    alert('Built-in default system roles cannot be deleted.');
    return;
  }
  if (!confirm(`Are you sure you want to delete role "${role.name}"?`)) return;
  try {
    const res = await axios.delete(`/api/v1/settings/roles/${role.id}`);
    if (res.data && res.data.success) {
      fetchRoles();
    } else {
      alert(res.data?.error || 'Failed to delete role.');
    }
  } catch (err: any) {
    alert(err.response?.data?.error || 'Failed to delete role.');
  }
};

const getRoleStats = (role: SystemRole) => {
  if (role.name.toUpperCase() === 'ADMIN') {
    return { manageCount: SYSTEM_FEATURES.length, readCount: 0, noneCount: 0 };
  }
  let manageCount = 0;
  let readCount = 0;
  let noneCount = 0;
  SYSTEM_FEATURES.forEach((f) => {
    const p = role.permissions?.[f.key] || 'none';
    if (p === 'manage') manageCount++;
    else if (p === 'read') readCount++;
    else noneCount++;
  });
  return { manageCount, readCount, noneCount };
};

// =================================================================
// IP ACCESS CONTROL
// =================================================================
const ipAccess = ref({ allowlist: '', blocklist: '', currentIp: '' });
const ipAccessSaving = ref(false);
const ipAccessNotice = ref<{ message: string; type: 'success' | 'error' } | null>(null);

const linesToList = (value: string) =>
  value
    .split('\n')
    .map((v) => v.trim())
    .filter(Boolean);

const fetchIPAccess = async () => {
  try {
    const res = await axios.get('/api/v1/settings/ip-access');
    if (res.data.success) {
      ipAccess.value = {
        allowlist: (res.data.data.allowlist || []).join('\n'),
        blocklist: (res.data.data.blocklist || []).join('\n'),
        currentIp: res.data.data.currentIp || '',
      };
    }
  } catch (err: any) {
    ipAccessNotice.value = { type: 'error', message: err.response?.data?.error || 'Failed to load IP access rules.' };
  }
};

const saveIPAccess = async () => {
  ipAccessSaving.value = true;
  try {
    const res = await axios.put('/api/v1/settings/ip-access', {
      allowlist: linesToList(ipAccess.value.allowlist),
      blocklist: linesToList(ipAccess.value.blocklist),
    });
    ipAccess.value.allowlist = (res.data.data.allowlist || []).join('\n');
    ipAccess.value.blocklist = (res.data.data.blocklist || []).join('\n');
    ipAccessNotice.value = { type: 'success', message: 'Saved. The new rules apply to the next request.' };
  } catch (err: any) {
    ipAccessNotice.value = { type: 'error', message: err.response?.data?.error || 'Failed to save IP access rules.' };
  } finally {
    ipAccessSaving.value = false;
  }
};

const allowCurrentIP = () => {
  if (!ipAccess.value.currentIp) return;
  const entries = linesToList(ipAccess.value.allowlist);
  if (!entries.includes(ipAccess.value.currentIp)) entries.push(ipAccess.value.currentIp);
  ipAccess.value.allowlist = entries.join('\n');
};

onMounted(() => {
  if (route.query.tab === 'services') {
    activeTab.value = 'services';
  } else if (route.query.tab === 'audit' || route.query.tab === 'activity') {
    activeTab.value = 'audit';
  } else if (route.query.tab === 'users') {
    activeTab.value = 'users';
  } else if (route.query.tab === 'smtp' || route.query.tab === 'email') {
    activeTab.value = 'smtp';
  } else if (route.query.tab === 'database') {
    activeTab.value = 'database';
  } else if (route.query.tab === 'telemetry') {
    activeTab.value = 'telemetry';
  } else if (route.query.tab === 'security' || route.query.tab === 'ip-access') {
    activeTab.value = 'security';
  }
  fetchUsers();
  fetchMFAStatus();
  fetchSMTP();
  fetchIPAccess();
  fetchRoles();
  fetchAuditLogs();
  fetchSystemLogs();
  fetchDatabaseConfig();
  fetchThreadConfig();
  fetchServices();
  startElapsedTicker();

  // Auto-poll services every 3 seconds for real-time daemon queue & thread tracking
  servicesPollTimer.value = setInterval(() => {
    if (activeTab.value === 'services' && !document.hidden) {
      fetchServices();
    }
  }, 5000);
});

const fetchServices = async (isManual = false) => {
  if (isManual) loadingServices.value = true;
  try {
    const res = await axios.get('/api/v1/services').catch(() => null);
    if (res && res.data && res.data.success && Array.isArray(res.data.data) && res.data.data.length > 0) {
      const existingMap = new Map(services.value.map((s) => [s.id, s]));

      services.value = res.data.data.map((s: any) => {
        const parts = (s.tq || '4:0').split(':');
        const th = parseInt(parts[0]?.trim()) || 4;
        const qd = parseInt(parts[1]?.trim()) || 0;
        const existing = existingMap.get(s.id);

        let elapsed = 4;
        if (s.updated) {
          const num = parseInt(s.updated);
          if (!isNaN(num)) elapsed = num;
          else if (existing?.elapsedSec !== undefined) elapsed = existing.elapsedSec;
        }

        return {
          id: s.id,
          name: s.type || s.name,
          status: (s.status || 'running') as 'running' | 'warning' | 'stopped',
          type: s.type || s.name,
          updated: s.updated
            ? s.updated.includes('ago')
              ? s.updated
              : `${s.updated} ago`
            : existing?.updated || '4 seconds ago',
          description: s.description,
          moduleKey: s.moduleKey,
          elapsedSec: elapsed,
          threads: th,
          queued: qd,
        };
      });
    }
  } catch (_) {
  } finally {
    if (isManual) loadingServices.value = false;
  }
};

onUnmounted(() => {
  if (tickerTimer.value) clearInterval(tickerTimer.value);
  if (servicesPollTimer.value) clearInterval(servicesPollTimer.value);
  if (systemLogTimer.value) clearInterval(systemLogTimer.value);
  if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
  if (logWs) logWs.close();
});
</script>

<template>
  <div class="space-y-6 w-full font-sans">
    <!-- Header -->
    <div
      class="border-b border-slate-200 dark:border-slate-800 pb-4 flex flex-col lg:flex-row lg:items-center justify-between gap-4"
    >
      <div>
        <div class="flex items-center gap-2">
          <InfoButton
            title="System Settings & Services"
            description="Manage HCP system parameters, background service daemons, user access control, database connection, and audit trail."
          />
          <h1 class="text-xl font-bold text-slate-900 dark:text-white tracking-tight">System Settings & Services</h1>
        </div>
        <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
          Manage system parameters, background services, users, database connection, and audit trail.
        </p>
      </div>

      <div>
        <ThemeToggle variant="button" :show-label="true" />
      </div>
    </div>

    <!-- Navigation Tabs -->
    <div
      class="flex flex-wrap items-center gap-2 border-b border-slate-300 dark:border-slate-800 pb-2 text-xs"
      role="tablist"
    >
      <button
        role="tab"
        :aria-selected="activeTab === 'services'"
        @click="activeTab = 'services'"
        :class="[
          'px-4 py-2 rounded-xl font-semibold transition flex items-center gap-2 cursor-pointer',
          activeTab === 'services'
            ? 'bg-[#4274D9] text-white border border-[#4274D9] shadow-sm font-bold'
            : 'text-slate-700 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800/40 border border-slate-200 dark:border-slate-800/60 bg-slate-50 dark:bg-transparent',
        ]"
      >
        <Activity class="w-3.5 h-3.5" />
        <span>Service Daemons ({{ services.length }})</span>
      </button>

      <button
        role="tab"
        :aria-selected="activeTab === 'users'"
        @click="activeTab = 'users'"
        :class="[
          'px-4 py-2 rounded-xl font-semibold transition flex items-center gap-2 cursor-pointer',
          activeTab === 'users'
            ? 'bg-[#4274D9] text-white border border-[#4274D9] shadow-sm font-bold'
            : 'text-slate-700 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800/40 border border-slate-200 dark:border-slate-800/60 bg-slate-50 dark:bg-transparent',
        ]"
      >
        <Users class="w-3.5 h-3.5" />
        <span>User Accounts ({{ users.length }})</span>
      </button>

      <button
        role="tab"
        :aria-selected="activeTab === 'smtp'"
        @click="activeTab = 'smtp'"
        :class="[
          'px-4 py-2 rounded-xl font-semibold transition flex items-center gap-2 cursor-pointer',
          activeTab === 'smtp'
            ? 'bg-[#4274D9] text-white border border-[#4274D9] shadow-sm font-bold'
            : 'text-slate-700 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800/40 border border-slate-200 dark:border-slate-800/60 bg-slate-50 dark:bg-transparent',
        ]"
      >
        <Mail class="w-3.5 h-3.5" />
        <span>Email / SMTP</span>
      </button>

      <button
        role="tab"
        :aria-selected="activeTab === 'database'"
        @click="activeTab = 'database'"
        :class="[
          'px-4 py-2 rounded-xl font-semibold transition flex items-center gap-2 cursor-pointer',
          activeTab === 'database'
            ? 'bg-[#4274D9] text-white border border-[#4274D9] shadow-sm font-bold'
            : 'text-slate-700 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800/40 border border-slate-200 dark:border-slate-800/60 bg-slate-50 dark:bg-transparent',
        ]"
      >
        <Database class="w-3.5 h-3.5" />
        <span>PostgreSQL Connection</span>
      </button>

      <button
        v-if="canTelemetry"
        role="tab"
        :aria-selected="activeTab === 'telemetry'"
        @click="activeTab = 'telemetry'"
        :class="[
          'px-4 py-2 rounded-xl font-semibold transition flex items-center gap-2 cursor-pointer',
          activeTab === 'telemetry'
            ? 'bg-[#4274D9] text-white border border-[#4274D9] shadow-sm font-bold'
            : 'text-slate-700 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800/40 border border-slate-200 dark:border-slate-800/60 bg-slate-50 dark:bg-transparent',
        ]"
      >
        <Radio class="w-3.5 h-3.5" />
        <span>Telemetry Export</span>
      </button>

      <button
        role="tab"
        :aria-selected="activeTab === 'security'"
        @click="activeTab = 'security'"
        :class="[
          'px-4 py-2 rounded-xl font-semibold transition flex items-center gap-2 cursor-pointer',
          activeTab === 'security'
            ? 'bg-[#4274D9] text-white border border-[#4274D9] shadow-sm font-bold'
            : 'text-slate-700 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800/40 border border-slate-200 dark:border-slate-800/60 bg-slate-50 dark:bg-transparent',
        ]"
      >
        <Shield class="w-3.5 h-3.5" />
        <span>IP Access Control</span>
      </button>

      <button
        role="tab"
        :aria-selected="activeTab === 'audit'"
        @click="activeTab = 'audit'"
        :class="[
          'px-4 py-2 rounded-xl font-semibold transition flex items-center gap-2 cursor-pointer',
          activeTab === 'audit'
            ? 'bg-[#4274D9] text-white border border-[#4274D9] shadow-sm font-bold'
            : 'text-slate-700 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800/40 border border-slate-200 dark:border-slate-800/60 bg-slate-50 dark:bg-transparent',
        ]"
      >
        <FileText class="w-3.5 h-3.5" />
        <span>Activity Logs</span>
      </button>
    </div>

    <!-- ============================================================= -->
    <!-- TAB 1: SERVICE DAEMONS (4 Core Columns + View Log Modal) -->
    <!-- ============================================================= -->
    <div v-if="activeTab === 'services'" class="space-y-4 animate-in fade-in duration-150">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex items-center gap-2">
          <div class="w-2.5 h-2.5 rounded-[2px] bg-emerald-500"></div>
          <h3 class="text-xs font-bold text-slate-900 dark:text-white uppercase tracking-wider">
            Active Service Daemons
          </h3>
        </div>

        <div class="flex items-center gap-2">
          <!-- Tune Threads Modal Button -->
          <button
            @click="openThreadModal"
            aria-label="Tune Threads"
            class="inline-flex items-center justify-center gap-1.5 min-w-10 px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-800 bg-white dark:bg-[#1b1e26] hover:bg-slate-50 dark:hover:bg-slate-800/60 text-slate-700 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white transition shadow-sm text-xs font-semibold cursor-pointer"
            title="Tune Worker Threads & Concurrency"
          >
            <SlidersHorizontal class="w-3.5 h-3.5 text-slate-500 dark:text-slate-400" />
            <span class="hidden sm:inline">Tune Threads</span>
          </button>

          <!-- Refresh button -->
          <button
            @click="fetchServices(true)"
            :disabled="loadingServices"
            aria-label="Refresh services"
            class="h-8 w-8 shrink-0 rounded-lg border border-slate-300 dark:border-slate-800 bg-white dark:bg-[#1b1e26] hover:bg-slate-50 dark:hover:bg-slate-800/60 text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white transition shadow-sm cursor-pointer disabled:opacity-50 inline-flex items-center justify-center"
            title="Refresh services"
          >
            <RotateCw
              class="w-3.5 h-3.5 text-slate-600 dark:text-slate-400"
              :class="{ 'animate-spin': loadingServices }"
            />
          </button>

          <!-- Search input daemon -->
          <div class="relative min-w-0 flex-1 sm:flex-none sm:w-64">
            <Search class="w-3.5 h-3.5 absolute left-3 top-2.5 text-slate-500 dark:text-slate-400" />
            <input
              v-model="servicesSearch"
              placeholder="Search daemon..."
              class="w-full bg-white dark:bg-[#1b1e26] border border-slate-300 dark:border-slate-800 rounded-lg pl-8 pr-3 py-1.5 text-xs text-slate-900 dark:text-white placeholder-slate-500 dark:placeholder-slate-400 focus:outline-none focus:border-brand-500 focus:ring-1 focus:ring-brand-500/30"
            />
          </div>
        </div>
      </div>

      <!-- 5 Core Columns Table (including T/Q) -->
      <div
        class="bg-white dark:bg-[#1b1e26] border border-slate-300 dark:border-slate-800 rounded-xl overflow-x-auto max-sm:overflow-visible shadow-sm"
      >
        <table class="w-full text-left text-xs border-collapse max-sm:block">
          <thead
            class="bg-slate-100 dark:bg-[#20242e] text-slate-700 dark:text-slate-400 text-[10px] uppercase font-bold tracking-wider border-b border-slate-300 dark:border-slate-800 select-none max-sm:hidden"
          >
            <tr>
              <th class="py-3 px-4 w-36">Service Status</th>
              <th class="py-3 px-4">Service Name</th>
              <th class="py-3 px-4 w-28 text-center">
                <div
                  class="inline-flex items-center justify-center gap-1 cursor-help"
                  title="Current threads / Queued tasks (Threads : Queued)"
                >
                  <span>T/Q</span>
                  <Info class="w-3 h-3 text-slate-400" />
                </div>
              </th>
              <th class="py-3 px-4 w-40">Last Update</th>
              <th class="py-3 px-4 w-28 text-center">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-200 dark:divide-slate-800/60 max-sm:block">
            <tr
              v-for="srv in filteredServices"
              :key="srv.id"
              class="hover:bg-slate-50 dark:hover:bg-slate-800/30 transition group max-sm:block max-sm:px-4 max-sm:py-2"
            >
              <!-- 1. Service Status -->
              <td
                class="py-3 px-4 whitespace-nowrap max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
              >
                <span
                  class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                  >Service Status</span
                >
                <div
                  class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded bg-emerald-50 dark:bg-emerald-500/10 border border-emerald-300 dark:border-emerald-500/30 text-emerald-800 dark:text-emerald-400 text-[11px] font-bold"
                >
                  <span class="w-1.5 h-1.5 rounded-full bg-emerald-500"></span>
                  <span class="uppercase">RUNNING</span>
                </div>
              </td>

              <!-- 2. Service Name -->
              <td
                class="py-3 px-4 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
              >
                <span
                  class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                  >Service Name</span
                >
                <div>
                  <div class="flex items-center gap-1.5">
                    <p
                      class="text-xs font-bold text-slate-900 dark:text-white group-hover:text-blue-700 dark:group-hover:text-emerald-400 transition"
                    >
                      {{ srv.name }}
                    </p>
                    <button
                      type="button"
                      @click="openServiceInfoModal(srv)"
                      class="text-slate-400 hover:text-blue-600 dark:hover:text-teal-400 cursor-pointer h-8 w-8 shrink-0 rounded transition inline-flex items-center justify-center"
                      title="View service purpose & technical architecture"
                    >
                      <Info class="w-3.5 h-3.5" />
                    </button>
                  </div>
                  <p class="text-[11px] text-slate-600 dark:text-slate-400 mt-0.5">{{ srv.description }}</p>
                </div>
              </td>

              <!-- 3. T/Q (Threads / Queued) -->
              <td
                class="py-3 px-4 whitespace-nowrap text-center max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
              >
                <span
                  class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                  >T/Q</span
                >
                <div
                  class="inline-flex items-center justify-center gap-1 px-2.5 py-0.5 rounded font-mono text-xs font-semibold border transition"
                  :class="
                    srv.queued > 0
                      ? 'bg-amber-500/10 border-amber-500/30 text-amber-600 dark:text-amber-400 font-bold'
                      : 'bg-slate-100 dark:bg-[#141824] border-slate-200 dark:border-slate-800 text-slate-700 dark:text-slate-300'
                  "
                  :title="`${srv.threads} Threads Concurrency / ${srv.queued} Queued Tasks`"
                >
                  <span>{{ srv.threads }}</span>
                  <span class="text-slate-400 dark:text-slate-500 font-normal">:</span>
                  <span
                    :class="
                      srv.queued > 0
                        ? 'text-amber-600 dark:text-amber-400 font-bold'
                        : 'text-slate-500 dark:text-slate-400'
                    "
                    >{{ srv.queued }}</span
                  >
                </div>
              </td>

              <!-- 4. Last Update (Live Ticker) -->
              <td
                class="py-3 px-4 whitespace-nowrap text-xs font-mono text-slate-700 dark:text-slate-300 font-medium max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
              >
                <span
                  class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                  >Last Update</span
                >
                <span>{{ srv.updated }}</span>
              </td>

              <!-- 5. Actions (View Log) -->
              <td
                class="py-3 px-4 text-center whitespace-nowrap max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
              >
                <span
                  class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                  >Actions</span
                >
                <button
                  @click="openViewLogModal(srv)"
                  class="px-3 py-1.5 rounded-lg bg-white hover:bg-slate-100 dark:bg-slate-800 dark:hover:bg-slate-700 text-slate-800 dark:text-slate-200 text-xs font-semibold border border-slate-300 dark:border-slate-700 transition inline-flex items-center gap-1.5 shadow-sm"
                >
                  <Terminal class="w-3.5 h-3.5 text-slate-500 dark:text-slate-400" />
                  <span>View Log</span>
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- ============================================================= -->
    <!-- TAB 3: USER ACCOUNTS & ROLE-BASED ACCESS CONTROL (RBAC) -->
    <!-- ============================================================= -->
    <div v-if="activeTab === 'users'" class="space-y-8 animate-in fade-in duration-150">
      <!-- Section 1: System Users -->
      <div class="space-y-3">
        <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
          <div>
            <h3
              class="text-xs font-bold text-slate-900 dark:text-white uppercase tracking-wider flex items-center gap-2"
            >
              <Users class="w-4 h-4 text-blue-500" />
              <span>User Accounts ({{ users.length }})</span>
            </h3>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">
              Manage operator logins, assign roles, and control account security credentials.
            </p>
          </div>
          <button
            @click="
              isUserModalOpen = true;
              userErrorMsg = '';
            "
            aria-label="Add User"
            class="flex items-center justify-center gap-1.5 min-w-10 px-3 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-500 text-white font-semibold text-xs transition shadow-sm self-start sm:self-auto"
          >
            <UserPlus class="w-3.5 h-3.5" />
            <span class="hidden sm:inline">Add User</span>
          </button>
        </div>

        <!-- User Management Feedback Banner -->
        <div
          v-if="userNotification"
          :class="[
            'p-3 rounded-xl text-xs flex items-center justify-between gap-2 border animate-in fade-in transition',
            userNotification.type === 'success'
              ? 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-400 border-emerald-500/30'
              : 'bg-rose-500/10 text-rose-700 dark:text-rose-400 border-rose-500/30',
          ]"
        >
          <div class="flex items-center gap-2">
            <CheckCircle2 v-if="userNotification.type === 'success'" class="w-4 h-4 shrink-0" />
            <AlertTriangle v-else class="w-4 h-4 shrink-0" />
            <span>{{ userNotification.message }}</span>
          </div>
          <button
            @click="userNotification = null"
            class="text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>

        <div
          class="bg-white dark:bg-[#1b1e26] border border-slate-200 dark:border-slate-800 rounded-xl overflow-hidden shadow-sm"
        >
          <div v-if="loadingUsers" class="p-8 text-center text-xs text-slate-400">
            <RotateCw class="w-5 h-5 animate-spin mx-auto mb-2 text-blue-500" />
            Loading user accounts...
          </div>
          <div v-else class="overflow-x-auto max-sm:overflow-visible">
            <table class="w-full text-left text-xs max-sm:block">
              <thead
                class="bg-slate-50 dark:bg-[#20242e] text-slate-600 dark:text-slate-400 text-[10px] uppercase font-bold tracking-wider border-b border-slate-200 dark:border-slate-800 max-sm:hidden"
              >
                <tr>
                  <th class="p-3">User</th>
                  <th class="p-3">Assigned Role</th>
                  <th class="p-3">Feature Access Overview</th>
                  <th class="p-3">Created</th>
                  <th class="p-3 text-right">Actions</th>
                </tr>
              </thead>
              <tbody
                class="divide-y divide-slate-200 dark:divide-slate-800/60 text-slate-700 dark:text-slate-300 max-sm:block"
              >
                <tr
                  v-for="u in users"
                  :key="u.id"
                  class="hover:bg-slate-50 dark:hover:bg-slate-800/30 transition max-sm:block max-sm:px-4 max-sm:py-2"
                >
                  <td
                    class="p-3 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                  >
                    <span
                      class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                      >User</span
                    >
                    <div class="flex items-center gap-2.5">
                      <div
                        class="w-7 h-7 rounded-full bg-blue-600/10 text-blue-600 dark:bg-blue-500/20 dark:text-blue-400 flex items-center justify-center font-bold text-xs"
                      >
                        {{ u.username.substring(0, 2).toUpperCase() }}
                      </div>
                      <div>
                        <div class="font-bold text-slate-900 dark:text-white flex items-center gap-1.5">
                          <span>{{ u.username }}</span>
                          <span
                            v-if="u.id === authStore.user?.id"
                            class="px-1.5 py-0.2 rounded text-[9px] font-bold bg-blue-100 text-blue-700 dark:bg-blue-500/20 dark:text-blue-300"
                          >
                            YOU
                          </span>
                          <span
                            v-if="u.forcePasswordChange"
                            class="px-1.5 py-0.2 rounded text-[9px] font-bold bg-amber-100 text-amber-700 dark:bg-amber-500/20 dark:text-amber-400"
                          >
                            RESET PENDING
                          </span>
                          <span
                            class="px-1.5 py-0.2 rounded text-[9px] font-bold"
                            :class="
                              u.mfaEnabled
                                ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-400'
                                : 'bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400'
                            "
                          >
                            {{ u.mfaEnabled ? 'MFA ON' : 'MFA OFF' }}
                          </span>
                          <span
                            v-if="u.email"
                            class="px-1.5 py-0.2 rounded text-[9px] font-bold"
                            :class="
                              u.emailVerified
                                ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-400'
                                : 'bg-amber-100 text-amber-700 dark:bg-amber-500/20 dark:text-amber-400'
                            "
                          >
                            {{ u.emailVerified ? 'EMAIL VERIFIED' : 'EMAIL UNVERIFIED' }}
                          </span>
                        </div>
                        <span class="text-[10px] text-slate-400 font-mono"
                          >UID: #{{ u.id }}<template v-if="u.email"> · {{ u.email }}</template></span
                        >
                      </div>
                    </div>
                  </td>
                  <td
                    class="p-3 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                  >
                    <span
                      class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                      >Assigned Role</span
                    >
                    <div class="flex items-center gap-2">
                      <select
                        :value="u.role"
                        @change="(e: any) => updateUserRole(u, e.target.value)"
                        :disabled="u.id === authStore.user?.id && u.role === 'ADMIN'"
                        class="bg-slate-100 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-xs font-semibold text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 transition cursor-pointer"
                      >
                        <option v-for="r in roles" :key="r.id" :value="r.name">
                          {{ r.name }}
                        </option>
                      </select>
                    </div>
                  </td>
                  <td
                    class="p-3 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                  >
                    <span
                      class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                      >Feature Access Overview</span
                    >
                    <div class="flex items-center gap-1.5 flex-wrap">
                      <span
                        v-if="u.role === 'ADMIN'"
                        class="px-2 py-0.5 rounded text-[10px] font-bold bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 border border-slate-300 dark:border-slate-700"
                      >
                        Full Unrestricted Access (All Features)
                      </span>
                      <template v-else>
                        <span
                          class="px-2 py-0.5 rounded text-[10px] font-bold bg-emerald-100 dark:bg-emerald-500/10 text-emerald-700 dark:text-emerald-400 border border-emerald-300 dark:border-emerald-500/30"
                        >
                          {{ Object.values(u.permissions || {}).filter((p) => p === 'manage').length }} Manage
                        </span>
                        <span
                          class="px-2 py-0.5 rounded text-[10px] font-bold bg-sky-100 dark:bg-sky-500/10 text-sky-700 dark:text-sky-400 border border-sky-300 dark:border-sky-500/30"
                        >
                          {{ Object.values(u.permissions || {}).filter((p) => p === 'read').length }} Read Only
                        </span>
                      </template>
                    </div>
                  </td>
                  <td
                    class="p-3 text-slate-500 dark:text-slate-400 font-mono text-[11px] max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                  >
                    <span
                      class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                      >Created</span
                    >
                    <div class="max-sm:min-w-0">
                      {{ u.createdAt ? new Date(u.createdAt).toLocaleDateString() : '-' }}
                    </div>
                  </td>
                  <td
                    class="p-3 text-right max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                  >
                    <span
                      class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                      >Actions</span
                    >
                    <div class="flex flex-wrap items-center justify-end gap-1">
                      <button
                        @click="openEditUserModal(u)"
                        class="h-8 w-8 shrink-0 rounded-lg text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800 transition cursor-pointer inline-flex items-center justify-center"
                        title="Edit User Account"
                      >
                        <Edit3 class="w-3.5 h-3.5" />
                      </button>
                      <button
                        v-if="u.email && !u.emailVerified"
                        @click="resendVerification(u)"
                        class="h-8 w-8 shrink-0 rounded-lg text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800 transition cursor-pointer inline-flex items-center justify-center"
                        title="Resend verification email"
                      >
                        <Mail class="w-3.5 h-3.5" />
                      </button>
                      <button
                        v-if="u.mfaEnabled && u.id !== authStore.user?.id"
                        @click="resetUserMFA(u)"
                        class="h-8 w-8 shrink-0 rounded-lg text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800 transition cursor-pointer inline-flex items-center justify-center"
                        title="Reset MFA"
                      >
                        <RefreshCw class="w-3.5 h-3.5" />
                      </button>
                      <button
                        v-if="u.id !== authStore.user?.id"
                        @click="openDeleteUserModal(u)"
                        class="h-8 w-8 shrink-0 rounded-lg text-slate-400 hover:text-rose-600 dark:hover:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-500/10 transition cursor-pointer inline-flex items-center justify-center"
                        title="Delete User Account"
                      >
                        <Trash2 class="w-3.5 h-3.5" />
                      </button>
                      <span v-else class="text-[10px] text-slate-400 dark:text-slate-500 italic px-1 select-none"
                        >Self</span
                      >
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <!-- Section 2: My Account MFA -->
      <div class="space-y-3 pt-4 border-t border-slate-200 dark:border-slate-800">
        <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div>
            <h3
              class="text-xs font-bold text-slate-900 dark:text-white uppercase tracking-wider flex items-center gap-2"
            >
              <Lock class="w-4 h-4 text-slate-500" />
              <span>My Account - Two-Factor Authentication (TOTP)</span>
            </h3>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">
              Protect your sign-in with an authenticator app (Google Authenticator, Authy, 1Password, etc.).
            </p>
          </div>
          <div class="flex items-center gap-2">
            <span
              class="text-[10px] font-bold px-2 py-0.5 rounded"
              :class="
                selfMfaEnabled
                  ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-400'
                  : 'bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400'
              "
            >
              {{ selfMfaEnabled ? 'ENABLED' : 'DISABLED' }}
            </span>
            <button
              v-if="!selfMfaEnabled"
              @click="startMFASetup"
              class="px-3 py-1.5 bg-slate-900 dark:bg-white text-white dark:text-slate-900 rounded-lg text-xs font-bold cursor-pointer"
            >
              Enable MFA
            </button>
            <button
              v-else
              @click="
                mfaDisableOpen = true;
                mfaCodeInput = '';
                mfaError = '';
              "
              class="px-3 py-1.5 bg-rose-600 hover:bg-rose-500 text-white rounded-lg text-xs font-bold cursor-pointer"
            >
              Disable MFA
            </button>
          </div>
        </div>

        <div
          v-if="mfaSetupData"
          class="p-4 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-[#141824] space-y-3"
        >
          <p class="text-xs text-slate-600 dark:text-slate-300">
            1. Scan this QR code or add the secret manually in your authenticator app.
          </p>
          <div class="flex flex-col sm:flex-row items-start gap-4">
            <img
              v-if="mfaQrUrl"
              :src="mfaQrUrl"
              alt="MFA QR"
              class="w-40 h-40 rounded-lg bg-white p-1 border border-slate-200 dark:border-slate-700"
            />
            <div class="space-y-2 text-xs">
              <div>
                <span class="text-slate-400">Secret:</span>
                <code
                  class="ml-1 px-1.5 py-0.5 rounded bg-slate-100 dark:bg-slate-800 font-mono text-slate-800 dark:text-slate-200"
                  >{{ mfaSetupData.secret }}</code
                >
              </div>
              <p class="text-slate-500 dark:text-slate-400">2. Enter the 6-digit code from the app to confirm.</p>
              <div class="flex items-center gap-2">
                <input
                  v-model="mfaCodeInput"
                  maxlength="6"
                  inputmode="numeric"
                  placeholder="123456"
                  class="w-28 bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-1.5 font-mono text-sm text-slate-900 dark:text-white focus:outline-none focus:border-slate-500"
                />
                <button
                  @click="confirmMFAEnable"
                  class="px-3 py-1.5 bg-blue-600 hover:bg-blue-500 text-white rounded-lg text-xs font-bold transition cursor-pointer"
                >
                  Confirm
                </button>
                <button
                  @click="
                    mfaSetupData = null;
                    mfaError = '';
                  "
                  class="px-3 py-1.5 text-xs text-slate-500 hover:text-slate-900 dark:hover:text-white cursor-pointer"
                >
                  Cancel
                </button>
              </div>
            </div>
          </div>
        </div>

        <div
          v-if="mfaDisableOpen"
          class="p-4 rounded-xl border border-rose-200 dark:border-rose-500/30 bg-rose-50 dark:bg-rose-500/5 space-y-2"
        >
          <p class="text-xs text-slate-700 dark:text-slate-300">
            Enter your current authenticator code to disable MFA.
          </p>
          <div class="flex items-center gap-2">
            <input
              v-model="mfaCodeInput"
              maxlength="6"
              inputmode="numeric"
              placeholder="123456"
              class="w-28 bg-white dark:bg-[#0e121c] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-1.5 font-mono text-sm text-slate-900 dark:text-white focus:outline-none focus:border-rose-500"
            />
            <button
              @click="confirmMFADisable"
              class="px-3 py-1.5 bg-rose-600 hover:bg-rose-500 text-white rounded-lg text-xs font-bold cursor-pointer"
            >
              Disable
            </button>
            <button
              @click="
                mfaDisableOpen = false;
                mfaError = '';
              "
              class="px-3 py-1.5 text-xs text-slate-500 hover:text-slate-900 dark:hover:text-white cursor-pointer"
            >
              Cancel
            </button>
          </div>
        </div>

        <p v-if="mfaError" class="text-xs text-rose-600 dark:text-rose-400">{{ mfaError }}</p>
      </div>

      <!-- Section 3: Roles & Granular Permission Matrix -->
      <div class="space-y-3 pt-4 border-t border-slate-200 dark:border-slate-800">
        <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
          <div>
            <h3
              class="text-xs font-bold text-slate-900 dark:text-white uppercase tracking-wider flex items-center gap-2"
            >
              <ShieldCheck class="w-4 h-4 text-purple-500" />
              <span>Roles & Granular Permissions Matrix</span>
            </h3>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">
              Configure feature access tiers: <strong>No Access</strong>, <strong>Read-Only</strong>, or
              <strong>Edit/Manage & Read</strong> for each system capability.
            </p>
          </div>
          <button
            @click="openCreateRoleModal"
            aria-label="New Custom Role"
            class="flex items-center justify-center gap-1.5 min-w-10 px-3 py-1.5 rounded-lg bg-purple-600 hover:bg-purple-500 text-white font-semibold text-xs transition shadow-sm self-start sm:self-auto"
          >
            <Plus class="w-3.5 h-3.5" />
            <span class="hidden sm:inline">New Custom Role</span>
          </button>
        </div>

        <!-- Role Cards Grid -->
        <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div
            v-for="r in roles"
            :key="r.id"
            class="p-4 rounded-xl border transition flex flex-col justify-between bg-white dark:bg-[#1b1e26] border-slate-200 dark:border-slate-800 hover:border-purple-400 dark:hover:border-purple-500/50 shadow-sm"
          >
            <div class="space-y-2.5">
              <div class="flex items-center justify-between">
                <div class="flex items-center gap-2">
                  <span class="font-bold text-slate-900 dark:text-white text-sm tracking-tight">{{ r.name }}</span>
                  <span
                    v-if="r.isDefault"
                    class="px-1.5 py-0.5 rounded text-[9px] font-bold uppercase tracking-wider bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-400 border border-slate-300 dark:border-slate-700"
                  >
                    System Built-in
                  </span>
                  <span
                    v-else
                    class="px-1.5 py-0.5 rounded text-[9px] font-bold uppercase tracking-wider bg-purple-100 dark:bg-purple-500/10 text-purple-700 dark:text-purple-400 border border-purple-300 dark:border-purple-500/30"
                  >
                    Custom Role
                  </span>
                </div>
              </div>

              <p class="text-xs text-slate-500 dark:text-slate-400 line-clamp-2 min-h-[32px]">
                {{ r.description || 'No description provided.' }}
              </p>

              <!-- Stats Pill Bar -->
              <div class="flex items-center gap-1.5 pt-1 text-[10px] font-mono">
                <span
                  class="px-2 py-0.5 rounded bg-emerald-50 dark:bg-emerald-500/10 text-emerald-700 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-500/20 font-bold"
                >
                  {{ getRoleStats(r).manageCount }} Manage
                </span>
                <span
                  class="px-2 py-0.5 rounded bg-sky-50 dark:bg-sky-500/10 text-sky-700 dark:text-sky-400 border border-sky-200 dark:border-sky-500/20 font-bold"
                >
                  {{ getRoleStats(r).readCount }} Read
                </span>
                <span
                  class="px-2 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-slate-500 dark:text-slate-400 border border-slate-200 dark:border-slate-700"
                >
                  {{ getRoleStats(r).noneCount }} Hidden
                </span>
              </div>
            </div>

            <div class="pt-4 mt-3 border-t border-slate-100 dark:border-slate-800/80 flex items-center justify-between">
              <button
                @click="openEditRoleModal(r)"
                class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-slate-100 hover:bg-slate-200 dark:bg-slate-800 dark:hover:bg-slate-700 text-slate-800 dark:text-slate-200 text-xs font-semibold transition"
              >
                <Edit3 class="w-3.5 h-3.5 text-purple-500" />
                <span>Configure Permissions</span>
              </button>

              <button
                v-if="!r.isDefault"
                @click="deleteRole(r)"
                class="h-8 w-8 shrink-0 rounded-lg text-slate-400 hover:text-red-500 hover:bg-red-50 dark:hover:bg-red-500/10 transition inline-flex items-center justify-center"
                title="Delete Custom Role"
              >
                <Trash2 class="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- ============================================================= -->
    <!-- TAB 4: POSTGRESQL CONNECTION -->
    <!-- ============================================================= -->
    <!-- TAB: Email Delivery (SMTP) -->
    <div v-if="activeTab === 'smtp'" class="space-y-4 animate-in fade-in duration-150">
      <!-- Section: Email delivery / SMTP -->
      <div
        class="p-4 bg-white dark:bg-[#1b1e26] border border-slate-200 dark:border-slate-800 rounded-xl space-y-3 max-w-5xl"
      >
        <div>
          <h3 class="text-xs font-bold text-slate-900 dark:text-white uppercase tracking-wider flex items-center gap-2">
            <Mail class="w-4 h-4 text-slate-500" />
            <span>Email Delivery (SMTP) &amp; Verification</span>
          </h3>
          <p class="text-[11px] text-slate-500 dark:text-slate-400">
            Configure the SMTP server used for account email verification. When enabled, users with an unverified email
            cannot sign in.
          </p>
        </div>

        <div
          v-if="smtpNotify"
          class="p-2.5 rounded-lg text-xs border"
          :class="
            smtpNotify.type === 'success'
              ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-700 dark:text-emerald-400'
              : 'bg-rose-500/10 border-rose-500/30 text-rose-700 dark:text-rose-400'
          "
        >
          {{ smtpNotify.message }}
        </div>

        <div
          class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3 bg-white dark:bg-[#14161b] border border-slate-200 dark:border-slate-800 rounded-xl p-4 text-xs"
        >
          <label class="flex items-center gap-2 cursor-pointer select-none">
            <input
              type="checkbox"
              v-model="smtpConfig.enabled"
              class="rounded border-slate-300 dark:border-slate-700 text-blue-600 focus:ring-0 cursor-pointer"
            />
            <span class="font-semibold text-slate-700 dark:text-slate-300">Enable outgoing email</span>
          </label>
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">SMTP Host</label>
            <input
              v-model="smtpConfig.host"
              placeholder="smtp.example.com"
              class="w-full bg-slate-50 dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-1.5 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
            />
          </div>
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Port</label>
            <input
              v-model.number="smtpConfig.port"
              type="number"
              class="w-full bg-slate-50 dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-1.5 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
            />
          </div>
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Username</label>
            <input
              v-model="smtpConfig.username"
              class="w-full bg-slate-50 dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-1.5 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
            />
          </div>
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Password</label>
            <input
              v-model="smtpConfig.password"
              type="password"
              :placeholder="smtpConfig.hasPassword ? '•••••••• (unchanged)' : ''"
              class="w-full bg-slate-50 dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-1.5 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
            />
          </div>
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Sender (From)</label>
            <input
              v-model="smtpConfig.from"
              type="email"
              placeholder="HCP <no-reply@example.com>"
              class="w-full bg-slate-50 dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-1.5 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
            />
          </div>
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Encryption</label>
            <select
              v-model="smtpConfig.tlsMode"
              class="w-full bg-slate-50 dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-1.5 text-slate-900 dark:text-white font-semibold focus:outline-none focus:border-blue-500"
            >
              <option value="starttls">STARTTLS (587)</option>
              <option value="tls">TLS (465)</option>
              <option value="none">None (insecure)</option>
            </select>
          </div>
          <div class="sm:col-span-2 lg:col-span-1">
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Test recipient</label>
            <input
              v-model="smtpTestTo"
              type="email"
              placeholder="you@example.com"
              class="w-full bg-slate-50 dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-1.5 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
            />
          </div>
          <div
            class="sm:col-span-2 lg:col-span-3 flex flex-wrap justify-end gap-2 pt-2 border-t border-slate-200 dark:border-slate-800"
          >
            <button
              @click="testSMTP"
              :disabled="smtpLoading"
              class="px-3 py-1.5 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 font-semibold cursor-pointer disabled:opacity-50"
            >
              Send Test Email
            </button>
            <button
              @click="saveSMTP"
              :disabled="smtpLoading"
              class="px-3.5 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-500 text-white font-semibold cursor-pointer disabled:opacity-50"
            >
              {{ smtpLoading ? 'Saving...' : 'Save SMTP' }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <div
      v-if="activeTab === 'database'"
      class="p-6 bg-[#171a23] border border-slate-800 rounded-xl space-y-4 max-w-5xl animate-in fade-in duration-150"
    >
      <div class="flex items-center justify-between border-b border-slate-800/80 pb-3">
        <div>
          <h3 class="text-xs font-bold text-white uppercase tracking-wider">PostgreSQL Connection Settings</h3>
          <p class="text-[11px] text-slate-400">
            Configure PostgreSQL database credentials, host endpoint, port, and TLS encryption
          </p>
        </div>
        <span
          class="px-2 py-0.5 rounded bg-emerald-500/10 text-emerald-400 border border-emerald-500/30 text-[10px] font-mono font-bold"
        >
          ACTIVE POOL
        </span>
      </div>

      <form @submit.prevent="saveDbConfig" class="space-y-4 text-xs">
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label class="block text-slate-400 mb-1 font-bold">Host</label>
            <input
              v-model="dbConfig.host"
              required
              placeholder="localhost"
              class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-1.5 text-white font-mono"
            />
          </div>
          <div>
            <label class="block text-slate-400 mb-1 font-bold">Port</label>
            <input
              v-model.number="dbConfig.port"
              type="number"
              required
              placeholder="5432"
              class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-1.5 text-white font-mono"
            />
          </div>
          <div>
            <label class="block text-slate-400 mb-1 font-bold">Database Name</label>
            <input
              v-model="dbConfig.database"
              required
              placeholder="hephaestus_db"
              class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-1.5 text-white font-mono"
            />
          </div>
          <div>
            <label class="block text-slate-400 mb-1 font-bold">User</label>
            <input
              v-model="dbConfig.user"
              required
              placeholder="hephaestus"
              class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-1.5 text-white font-mono"
            />
          </div>
        </div>

        <div>
          <label class="block text-slate-400 mb-1 font-bold">Password</label>
          <input
            v-model="dbConfig.password"
            type="password"
            placeholder="••••••••••••••••"
            class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-1.5 text-white font-mono"
          />
          <p class="text-[10px] text-slate-500 mt-1">Leave blank to retain existing encrypted database password</p>
        </div>

        <div class="pt-1">
          <label class="flex items-center gap-2 cursor-pointer text-slate-300">
            <input
              type="checkbox"
              v-model="dbConfig.ssl"
              class="rounded bg-[#0f1219] border-slate-700 text-[#4274D9] focus:ring-0 w-4 h-4 cursor-pointer"
            />
            <span class="font-medium">Use SSL / TLS Encrypted Connection (sslmode=require)</span>
          </label>
        </div>

        <!-- Connection Pool & Resource Tuning -->
        <div class="pt-3 border-t border-slate-800/80 space-y-3">
          <div>
            <h4 class="text-xs font-bold text-white uppercase tracking-wider flex items-center gap-1.5">
              <span>Connection Pool & Resource Tuning</span>
            </h4>
            <p class="text-[10px] text-slate-400">
              Tune connection pool boundaries to optimize RAM and CPU overhead. Smaller pools (e.g. 5–10) are
              recommended for 1GB/2GB VPS.
            </p>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-slate-400 mb-1 font-bold">Max Pool Connections</label>
              <input
                v-model.number="dbConfig.maxConns"
                type="number"
                min="1"
                max="1000"
                placeholder="25"
                class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-1.5 text-white font-mono text-xs"
              />
              <p class="text-[9px] text-slate-500 mt-0.5">
                Maximum concurrent connections in pool (Default: 25, Max: 1000)
              </p>
            </div>
            <div>
              <label class="block text-slate-400 mb-1 font-bold">Min Idle Connections</label>
              <input
                v-model.number="dbConfig.minConns"
                type="number"
                min="0"
                max="500"
                placeholder="5"
                class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-1.5 text-white font-mono text-xs"
              />
              <p class="text-[9px] text-slate-500 mt-0.5">Minimum warm connections kept open (Default: 5, Max: 500)</p>
            </div>
            <div>
              <label class="block text-slate-400 mb-1 font-bold">Max Idle Duration (Seconds)</label>
              <input
                v-model.number="dbConfig.maxConnIdleTime"
                type="number"
                min="10"
                placeholder="600"
                class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-1.5 text-white font-mono text-xs"
              />
              <p class="text-[9px] text-slate-500 mt-0.5">
                Timeout before closing inactive connections (Default: 600s)
              </p>
            </div>
            <div>
              <label class="block text-slate-400 mb-1 font-bold">Max Lifetime (Seconds)</label>
              <input
                v-model.number="dbConfig.maxConnLifetime"
                type="number"
                min="60"
                placeholder="3600"
                class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-1.5 text-white font-mono text-xs"
              />
              <p class="text-[9px] text-slate-500 mt-0.5">Max connection duration before recycle (Default: 3600s)</p>
            </div>
          </div>
        </div>

        <div
          v-if="dbStatus"
          :class="[
            'p-3 rounded-lg border text-xs font-mono',
            dbStatus.success
              ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-400'
              : 'bg-rose-500/10 border-rose-500/30 text-rose-400',
          ]"
        >
          {{ dbStatus.message }}
        </div>

        <div class="pt-3 border-t border-slate-800 flex items-center justify-between">
          <button
            type="button"
            @click="testDbConnection"
            :disabled="dbTesting"
            class="px-4 py-2 bg-slate-100 hover:bg-slate-200 dark:bg-[#20242e] dark:hover:bg-[#282d3a] text-slate-700 hover:text-slate-900 dark:text-slate-200 text-xs font-bold rounded-lg border border-slate-300 dark:border-slate-700 transition disabled:opacity-50 cursor-pointer"
          >
            {{ dbTesting ? 'TESTING...' : 'Test Connection' }}
          </button>

          <button
            type="submit"
            :disabled="dbSaving"
            class="px-4 py-2 bg-[#4274D9] hover:bg-[#3461c2] text-white text-xs font-bold rounded-lg transition disabled:opacity-50"
          >
            {{ dbSaving ? 'SAVING...' : 'Save & Apply Config' }}
          </button>
        </div>
      </form>
    </div>

    <!-- ============================================================= -->
    <!-- TAB 4: ACTIVITY LOGS & AUDIT TRAIL -->
    <!-- ============================================================= -->
    <div v-if="activeTab === 'telemetry'" class="space-y-4 animate-in fade-in duration-150">
      <div>
        <h2 class="text-sm font-bold text-slate-900 dark:text-white">Telemetry Export</h2>
        <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
          Send HCP traces and logs over OpenTelemetry (OTLP). Traces and logs can target different endpoints.
        </p>
      </div>
      <TelemetryExportSettings />
    </div>

    <div v-if="activeTab === 'security'" class="space-y-4 animate-in fade-in duration-150">
      <div
        class="p-4 bg-white dark:bg-[#1b1e26] border border-slate-200 dark:border-slate-800 rounded-xl space-y-3 max-w-5xl"
      >
        <div>
          <h3 class="text-xs font-bold text-slate-900 dark:text-white uppercase tracking-wider flex items-center gap-2">
            <Shield class="w-4 h-4 text-slate-500" />
            <span>Login IP Allowlist &amp; Blocklist</span>
          </h3>
          <p class="text-[11px] text-slate-500 dark:text-slate-400">
            The blocklist always wins. When the allowlist has entries, only those addresses may sign in or call the API,
            even if the panel URL is public. One IP or CIDR per line (IPv4 or IPv6). Applies to the panel API and login
            only, not to public status pages.
          </p>
        </div>

        <div
          v-if="ipAccessNotice"
          class="p-2.5 rounded-lg text-xs border"
          :class="
            ipAccessNotice.type === 'success'
              ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-700 dark:text-emerald-400'
              : 'bg-rose-500/10 border-rose-500/30 text-rose-700 dark:text-rose-400'
          "
        >
          {{ ipAccessNotice.message }}
        </div>

        <div class="flex flex-wrap items-center gap-2 text-xs">
          <span class="font-semibold text-slate-700 dark:text-slate-300">Your current IP</span>
          <code
            class="font-mono px-2 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-200"
            >{{ ipAccess.currentIp || 'unknown' }}</code
          >
          <button
            @click="allowCurrentIP"
            :disabled="!ipAccess.currentIp"
            class="px-2.5 h-8 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 font-semibold disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer"
          >
            Add my IP to allowlist
          </button>
        </div>

        <div class="grid grid-cols-1 lg:grid-cols-2 gap-3">
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold text-xs"
              >Allowlist
              <span class="font-normal text-slate-500 dark:text-slate-400">(empty = everyone not blocked)</span></label
            >
            <textarea
              v-model="ipAccess.allowlist"
              rows="6"
              spellcheck="false"
              placeholder="103.42.245.10&#10;10.20.3.0/24"
              class="w-full bg-slate-50 dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono text-xs focus:outline-none focus:border-blue-500"
            ></textarea>
          </div>
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold text-xs"
              >Blocklist <span class="font-normal text-slate-500 dark:text-slate-400">(always denied)</span></label
            >
            <textarea
              v-model="ipAccess.blocklist"
              rows="6"
              spellcheck="false"
              placeholder="203.0.113.9&#10;198.51.100.0/24"
              class="w-full bg-slate-50 dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono text-xs focus:outline-none focus:border-blue-500"
            ></textarea>
          </div>
        </div>

        <p class="text-[11px] text-amber-600 dark:text-amber-400">
          Saving is refused if your current IP would be blocked. If you still lock yourself out, clear
          <code class="font-mono">security_ip_allowlist</code> and
          <code class="font-mono">security_ip_blocklist</code> in the <code class="font-mono">app_config</code> table.
        </p>

        <div class="flex justify-end gap-2 pt-2 border-t border-slate-200 dark:border-slate-800">
          <button
            @click="saveIPAccess"
            :disabled="ipAccessSaving"
            class="px-3.5 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-xs font-semibold disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer"
          >
            {{ ipAccessSaving ? 'Saving...' : 'Save IP rules' }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="activeTab === 'audit'" class="space-y-4 animate-in fade-in duration-150">
      <div
        class="flex flex-col sm:flex-row sm:items-center justify-between gap-3 bg-white dark:bg-[#141824] p-3.5 rounded-xl border border-slate-200 dark:border-slate-800 shadow-sm"
      >
        <div class="flex items-center gap-3">
          <div
            class="flex items-center p-1 bg-slate-100 dark:bg-slate-800/80 rounded-lg border border-slate-200 dark:border-slate-700/60 text-xs"
          >
            <button
              @click="
                logViewMode = 'audit';
                fetchAuditLogs();
              "
              :class="[
                'px-3 py-1.5 rounded-md font-semibold transition flex items-center gap-1.5',
                logViewMode === 'audit'
                  ? 'bg-[#4274D9] text-white shadow-sm'
                  : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white',
              ]"
            >
              <ShieldCheck class="w-3.5 h-3.5" />
              <span>Activity Audit Trail ({{ auditLogs.length }})</span>
            </button>
            <button
              @click="
                logViewMode = 'system';
                fetchSystemLogs();
              "
              :class="[
                'px-3 py-1.5 rounded-md font-semibold transition flex items-center gap-1.5',
                logViewMode === 'system'
                  ? 'bg-[#4274D9] text-white shadow-sm'
                  : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white',
              ]"
            >
              <Terminal class="w-3.5 h-3.5" />
              <span>System & Console Logs ({{ systemLogs.length }})</span>
            </button>
          </div>
        </div>

        <button
          @click="refreshCurrentLogs"
          aria-label="Refresh"
          class="flex items-center justify-center gap-1.5 min-w-10 px-3 py-1.5 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 border border-slate-200 dark:border-slate-700 text-xs font-semibold transition shadow-sm self-start sm:self-auto cursor-pointer"
        >
          <RotateCw class="w-3.5 h-3.5 text-slate-500 dark:text-slate-400" :class="{ 'animate-spin': loadingLogs }" />
          <span class="hidden sm:inline">Refresh</span>
        </button>
      </div>

      <!-- Table 1: Security & User Audit Logs (Database) -->
      <div
        v-if="logViewMode === 'audit'"
        class="bg-white dark:bg-[#141824] border border-slate-200 dark:border-slate-800 rounded-xl overflow-hidden shadow-sm"
      >
        <div class="overflow-x-auto max-sm:overflow-visible">
          <table class="w-full text-left text-xs max-sm:block">
            <thead
              class="bg-slate-50 dark:bg-[#1a202c] text-slate-700 dark:text-slate-300 text-[10px] uppercase font-bold tracking-wider border-b border-slate-200 dark:border-slate-800 max-sm:hidden"
            >
              <tr>
                <th class="p-3 w-44">Timestamp</th>
                <th class="p-3 w-32">Actor / User</th>
                <th class="p-3 w-32">Src IP</th>
                <th class="p-3 w-24">Module</th>
                <th class="p-3 w-36">Action</th>
                <th class="p-3">Details</th>
                <th class="p-3 w-28 text-right">Status</th>
              </tr>
            </thead>
            <tbody
              class="divide-y divide-slate-100 dark:divide-slate-800/60 text-slate-800 dark:text-slate-200 max-sm:block"
            >
              <tr
                v-for="log in auditLogs"
                :key="log.id"
                class="hover:bg-slate-50/80 dark:hover:bg-slate-800/30 transition max-sm:block max-sm:px-4 max-sm:py-2"
              >
                <td
                  class="p-3 text-slate-500 dark:text-slate-400 font-mono text-[11px] whitespace-nowrap max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                >
                  <span
                    class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                    >Timestamp</span
                  >
                  <div class="max-sm:min-w-0">
                    {{ new Date(log.timestamp).toLocaleString() }}
                  </div>
                </td>
                <td
                  class="p-3 font-semibold text-slate-900 dark:text-white max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                >
                  <span
                    class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                    >Actor / User</span
                  >
                  <span
                    v-if="log.username"
                    class="px-2 py-0.5 rounded bg-blue-50 dark:bg-blue-900/30 text-blue-700 dark:text-blue-300 font-mono text-[11px]"
                  >
                    {{ log.username }}
                  </span>
                  <span v-else class="text-slate-400 dark:text-slate-500 italic text-[11px]"> Anonymous </span>
                </td>
                <td
                  class="p-3 font-mono text-slate-600 dark:text-slate-300 text-[11px] whitespace-nowrap max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                >
                  <span
                    class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                    >Src IP</span
                  >
                  <span
                    v-if="log.ipAddress"
                    class="px-2 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 font-mono text-[10px]"
                  >
                    {{ log.ipAddress }}
                  </span>
                  <span v-else class="text-slate-400 dark:text-slate-500 italic text-[11px]">-</span>
                </td>
                <td
                  class="p-3 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                >
                  <span
                    class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                    >Module</span
                  >
                  <span
                    class="px-2 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 font-semibold text-[10px]"
                  >
                    {{ log.module }}
                  </span>
                </td>
                <td
                  class="p-3 font-medium max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                >
                  <span
                    class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                    >Action</span
                  >
                  <div class="max-sm:min-w-0">
                    {{ log.action }}
                  </div>
                </td>
                <td
                  class="p-3 text-slate-600 dark:text-slate-300 font-mono text-[11px] break-all max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                >
                  <span
                    class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                    >Details</span
                  >
                  <div class="max-sm:min-w-0">
                    {{ log.details }}
                  </div>
                </td>
                <td
                  class="p-3 text-right max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                >
                  <span
                    class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                    >Status</span
                  >
                  <span
                    class="px-2 py-0.5 rounded text-[10px] font-bold uppercase tracking-wider"
                    :class="
                      log.status === 'SUCCESS'
                        ? 'bg-emerald-100 dark:bg-emerald-500/20 text-emerald-700 dark:text-emerald-400'
                        : 'bg-red-100 dark:bg-red-500/20 text-red-700 dark:text-red-400'
                    "
                  >
                    {{ log.status }}
                  </span>
                </td>
              </tr>
              <tr v-if="auditLogs.length === 0" class="max-sm:block max-sm:px-4 max-sm:py-2">
                <td
                  colspan="7"
                  class="p-8 text-center text-slate-400 dark:text-slate-500 max-sm:block max-sm:text-center"
                >
                  No security or user activity logs recorded yet.
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- Table 2: System Console Logs -->
      <div v-else class="space-y-3">
        <!-- System Logs Toolbar -->
        <div
          class="bg-white dark:bg-[#141824] p-3 rounded-xl border border-slate-200 dark:border-slate-800 shadow-sm flex flex-col lg:flex-row lg:items-center justify-between gap-3 text-xs"
        >
          <!-- Left: Search & Filters -->
          <div class="flex flex-wrap items-center gap-2 flex-1">
            <!-- Search Input -->
            <div class="relative min-w-[200px] flex-1 max-w-md">
              <Search class="w-3.5 h-3.5 absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
              <input
                v-model="systemLogSearch"
                @input="onSearchInput"
                type="text"
                placeholder="Search message, IP, path, status, module..."
                class="w-full pl-8 pr-7 py-1.5 bg-slate-50 dark:bg-[#0f1219] border border-slate-200 dark:border-slate-700 rounded-lg text-xs text-slate-900 dark:text-white placeholder-slate-400 focus:outline-none focus:border-blue-500 font-sans"
              />
              <button
                v-if="systemLogSearch"
                @click="
                  systemLogSearch = '';
                  fetchSystemLogs();
                "
                class="absolute right-2 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200"
              >
                <X class="w-3.5 h-3.5" />
              </button>
            </div>

            <!-- Module Filter Dropdown -->
            <div class="flex items-center gap-1.5">
              <select
                v-model="systemLogModule"
                @change="fetchSystemLogs"
                class="bg-slate-50 dark:bg-[#0f1219] border border-slate-200 dark:border-slate-700 rounded-lg px-2.5 py-1.5 text-xs text-slate-700 dark:text-slate-200 focus:outline-none focus:border-blue-500 font-sans"
              >
                <option value="ALL">All Modules</option>
                <option v-for="mod in systemLogModules" :key="mod" :value="mod">{{ mod }}</option>
              </select>
            </div>

            <!-- Level Pills -->
            <div
              class="flex items-center bg-slate-100 dark:bg-slate-800/80 p-0.5 rounded-lg border border-slate-200 dark:border-slate-700/60 font-medium"
            >
              <button
                v-for="lvl in ['ALL', 'ERROR', 'WARN', 'INFO', 'DEBUG']"
                :key="lvl"
                @click="
                  systemLogLevel = lvl;
                  fetchSystemLogs();
                "
                :class="[
                  'px-2 h-8 rounded text-[10px] font-bold transition',
                  systemLogLevel === lvl
                    ? 'bg-white dark:bg-slate-700 text-slate-900 dark:text-white shadow-sm'
                    : 'text-slate-500 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white',
                ]"
              >
                {{ lvl }}
              </button>
            </div>
          </div>

          <!-- Right: Controls & Actions -->
          <div class="flex items-center gap-2 shrink-0">
            <!-- Row Limit -->
            <div class="flex items-center gap-1 text-[11px] text-slate-500 dark:text-slate-400">
              <span>Limit:</span>
              <select
                v-model.number="systemLogLimit"
                @change="fetchSystemLogs"
                class="bg-slate-50 dark:bg-[#0f1219] border border-slate-200 dark:border-slate-700 rounded-md px-1.5 py-1 text-xs text-slate-700 dark:text-slate-200 font-mono"
              >
                <option :value="50">50</option>
                <option :value="150">150</option>
                <option :value="300">300</option>
                <option :value="500">500</option>
              </select>
            </div>

            <!-- Auto-Refresh Toggle -->
            <button
              @click="toggleAutoRefresh"
              :class="[
                'flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border text-xs font-semibold transition',
                autoRefreshSystemLogs
                  ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-600 dark:text-emerald-400'
                  : 'bg-slate-50 dark:bg-slate-800 border-slate-200 dark:border-slate-700 text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-700',
              ]"
              title="Toggle Live Auto-refresh every 4s"
            >
              <span
                class="w-2 h-2 rounded-full"
                :class="autoRefreshSystemLogs ? 'bg-emerald-500 animate-pulse' : 'bg-slate-400'"
              ></span>
              <span>Live Auto</span>
            </button>

            <!-- Export Button -->
            <button
              @click="exportSystemLogs"
              :disabled="systemLogs.length === 0"
              aria-label="Export"
              class="flex items-center justify-center gap-1.5 min-w-10 px-2.5 py-1.5 rounded-lg bg-slate-50 dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 border border-slate-200 dark:border-slate-700 text-slate-600 dark:text-slate-300 text-xs font-semibold transition disabled:opacity-50"
              title="Export visible logs as JSON"
            >
              <Download class="w-3.5 h-3.5 text-slate-400" />
              <span class="hidden sm:inline">Export</span>
            </button>
          </div>
        </div>

        <!-- Logs Table -->
        <div
          class="bg-white dark:bg-[#141824] border border-slate-200 dark:border-slate-800 rounded-xl overflow-hidden shadow-sm"
        >
          <div class="overflow-x-auto max-sm:overflow-visible">
            <table class="w-full text-left text-xs font-mono max-sm:block">
              <thead
                class="bg-slate-50 dark:bg-[#1a202c] text-slate-700 dark:text-slate-300 text-[10px] uppercase font-bold tracking-wider border-b border-slate-200 dark:border-slate-800 max-sm:hidden"
              >
                <tr>
                  <th class="p-3 w-8"></th>
                  <th class="p-3 w-44">Timestamp</th>
                  <th class="p-3 w-20">Level</th>
                  <th class="p-3 w-24">Module</th>
                  <th class="p-3">Log Message & Details</th>
                  <th class="p-3 w-24 text-right font-sans">Actions</th>
                </tr>
              </thead>
              <tbody
                class="divide-y divide-slate-100 dark:divide-slate-800/60 text-slate-800 dark:text-slate-200 max-sm:block"
              >
                <template v-for="(log, idx) in systemLogs" :key="idx">
                  <tr
                    @click="toggleExpandLog(idx)"
                    class="hover:bg-slate-50/80 dark:hover:bg-slate-800/30 transition cursor-pointer select-text max-sm:block max-sm:px-4 max-sm:py-2"
                    :class="{ 'bg-slate-50/60 dark:bg-slate-800/20': expandedLogIndex === idx }"
                  >
                    <!-- Expand Icon -->
                    <td
                      class="p-3 text-center max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                    >
                      <ChevronDown v-if="expandedLogIndex === idx" class="w-3.5 h-3.5 text-slate-400" />
                      <ChevronRight v-else class="w-3.5 h-3.5 text-slate-400" />
                    </td>

                    <!-- Timestamp -->
                    <td
                      class="p-3 text-slate-500 dark:text-slate-400 text-[11px] whitespace-nowrap max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                    >
                      <span
                        class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                        >Timestamp</span
                      >
                      <div class="max-sm:min-w-0">
                        {{ log.timestamp }}
                      </div>
                    </td>

                    <!-- Level Badge -->
                    <td
                      class="p-3 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                    >
                      <span
                        class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                        >Level</span
                      >
                      <span
                        class="px-1.5 py-0.5 rounded text-[9px] font-bold uppercase tracking-wider"
                        :class="[
                          log.level === 'ERROR'
                            ? 'bg-rose-500/10 border border-rose-500/20 text-rose-600 dark:text-rose-400'
                            : log.level === 'WARN'
                              ? 'bg-amber-500/10 border border-amber-500/20 text-amber-600 dark:text-amber-400'
                              : log.level === 'DEBUG'
                                ? 'bg-slate-100 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 text-slate-600 dark:text-slate-400'
                                : 'bg-emerald-500/10 border border-emerald-500/20 text-emerald-600 dark:text-emerald-400',
                        ]"
                      >
                        {{ log.level }}
                      </span>
                    </td>

                    <!-- Module -->
                    <td
                      class="p-3 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                    >
                      <span
                        class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                        >Module</span
                      >
                      <span
                        class="px-2 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 font-semibold text-[10px]"
                      >
                        {{ log.module }}
                      </span>
                    </td>

                    <!-- Message with contextual pills -->
                    <td
                      class="p-3 text-slate-800 dark:text-slate-200 break-all leading-relaxed max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                    >
                      <span
                        class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                        >Log Message &amp; Details</span
                      >
                      <div class="max-sm:min-w-0">
                        <div
                          class="flex flex-wrap items-center gap-1.5 mb-1"
                          v-if="log.fields && (log.fields.method || log.fields.status || log.fields.client_ip)"
                        >
                          <!-- HTTP Method -->
                          <span
                            v-if="log.fields.method"
                            class="px-1.5 py-0.2 rounded text-[10px] font-bold"
                            :class="[
                              log.fields.method === 'GET'
                                ? 'bg-blue-500/10 text-blue-600 dark:text-blue-400 border border-blue-500/20'
                                : log.fields.method === 'POST'
                                  ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20'
                                  : log.fields.method === 'DELETE'
                                    ? 'bg-rose-500/10 text-rose-600 dark:text-rose-400 border border-rose-500/20'
                                    : 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/20',
                            ]"
                          >
                            {{ log.fields.method }}
                          </span>

                          <!-- HTTP Status Code -->
                          <span
                            v-if="log.fields.status"
                            class="px-1.5 py-0.2 rounded text-[10px] font-bold"
                            :class="[
                              log.fields.status >= 500
                                ? 'bg-rose-500/10 text-rose-600 dark:text-rose-400 border border-rose-500/20'
                                : log.fields.status >= 400
                                  ? 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/20'
                                  : 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20',
                            ]"
                          >
                            {{ log.fields.status }}
                          </span>

                          <!-- Client IP -->
                          <span
                            v-if="log.fields.client_ip"
                            class="px-1.5 py-0.2 rounded bg-slate-100 dark:bg-slate-800/80 text-slate-600 dark:text-slate-400 border border-slate-200 dark:border-slate-700 text-[10px]"
                          >
                            {{ log.fields.client_ip }}
                          </span>

                          <!-- Latency -->
                          <span
                            v-if="log.fields.latency_ms !== undefined"
                            class="px-1.5 py-0.2 rounded bg-slate-100 dark:bg-slate-800/80 text-slate-600 dark:text-slate-400 text-[10px]"
                          >
                            {{ log.fields.latency_ms }} ms
                          </span>
                        </div>

                        <span class="text-xs font-mono">{{ log.message }}</span>
                      </div>
                    </td>

                    <!-- Action / Copy -->
                    <td
                      class="p-3 text-right shrink-0 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                      @click.stop
                    >
                      <span
                        class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                        >Actions</span
                      >
                      <button
                        @click="copyLogContent(log, idx)"
                        class="px-2 h-8 rounded bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-600 dark:text-slate-300 text-[10px] font-sans font-medium transition inline-flex items-center gap-1 border border-slate-200 dark:border-slate-700"
                      >
                        <Check v-if="copiedLogIndex === idx" class="w-3 h-3 text-emerald-500" />
                        <Copy v-else class="w-3 h-3 text-slate-400" />
                        <span>{{ copiedLogIndex === idx ? 'Copied' : 'Copy' }}</span>
                      </button>
                    </td>
                  </tr>

                  <!-- Expanded Details Row -->
                  <tr
                    v-if="expandedLogIndex === idx"
                    class="bg-slate-50/90 dark:bg-[#0c0f17] border-y border-slate-200 dark:border-slate-800/80 max-sm:block max-sm:px-4 max-sm:py-2"
                  >
                    <td colspan="6" class="p-4 space-y-3 max-sm:block">
                      <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3 text-xs font-sans">
                        <div
                          class="bg-white dark:bg-[#141824] p-2.5 rounded-lg border border-slate-200 dark:border-slate-800"
                        >
                          <span class="text-[10px] text-slate-400 block uppercase font-bold tracking-wider"
                            >Timestamp (ISO)</span
                          >
                          <span class="font-mono text-slate-800 dark:text-slate-200 text-xs">{{ log.timestamp }}</span>
                        </div>
                        <div
                          class="bg-white dark:bg-[#141824] p-2.5 rounded-lg border border-slate-200 dark:border-slate-800"
                        >
                          <span class="text-[10px] text-slate-400 block uppercase font-bold tracking-wider"
                            >Module / Level</span
                          >
                          <span class="font-mono text-slate-800 dark:text-slate-200 text-xs"
                            >{{ log.module }} • {{ log.level }}</span
                          >
                        </div>
                        <div
                          v-if="log.fields?.client_ip"
                          class="bg-white dark:bg-[#141824] p-2.5 rounded-lg border border-slate-200 dark:border-slate-800"
                        >
                          <span class="text-[10px] text-slate-400 block uppercase font-bold tracking-wider"
                            >Client IP / Origin</span
                          >
                          <span class="font-mono text-slate-800 dark:text-slate-200 text-xs">{{
                            log.fields.client_ip
                          }}</span>
                        </div>
                        <div
                          v-if="log.fields?.latency_ms !== undefined"
                          class="bg-white dark:bg-[#141824] p-2.5 rounded-lg border border-slate-200 dark:border-slate-800"
                        >
                          <span class="text-[10px] text-slate-400 block uppercase font-bold tracking-wider"
                            >Latency / Execution</span
                          >
                          <span class="font-mono text-slate-800 dark:text-slate-200 text-xs"
                            >{{ log.fields.latency_ms }} ms</span
                          >
                        </div>
                      </div>

                      <!-- User Agent / Path / Query if available -->
                      <div
                        v-if="log.fields?.user_agent || log.fields?.path || log.fields?.query"
                        class="bg-white dark:bg-[#141824] p-3 rounded-lg border border-slate-200 dark:border-slate-800 space-y-1.5 text-xs font-sans"
                      >
                        <div v-if="log.fields?.path" class="flex items-center gap-2">
                          <span class="text-[10px] text-slate-400 uppercase font-bold w-24 shrink-0">Path:</span>
                          <span class="font-mono text-slate-800 dark:text-slate-200">{{ log.fields.path }}</span>
                        </div>
                        <div v-if="log.fields?.query" class="flex items-center gap-2">
                          <span class="text-[10px] text-slate-400 uppercase font-bold w-24 shrink-0">Query:</span>
                          <span class="font-mono text-slate-800 dark:text-slate-200">{{ log.fields.query }}</span>
                        </div>
                        <div v-if="log.fields?.user_agent" class="flex items-start gap-2">
                          <span class="text-[10px] text-slate-400 uppercase font-bold w-24 shrink-0 mt-0.5"
                            >User-Agent:</span
                          >
                          <span class="font-mono text-slate-600 dark:text-slate-400 text-[11px] break-all">{{
                            log.fields.user_agent
                          }}</span>
                        </div>
                        <div
                          v-if="log.fields?.error"
                          class="flex items-start gap-2 pt-1 border-t border-slate-100 dark:border-slate-800"
                        >
                          <span class="text-[10px] text-rose-500 uppercase font-bold w-24 shrink-0 mt-0.5">Error:</span>
                          <span class="font-mono text-rose-600 dark:text-rose-400 text-[11px] break-all">{{
                            log.fields.error
                          }}</span>
                        </div>
                      </div>

                      <!-- Raw JSON Payload View -->
                      <div class="space-y-1">
                        <div class="flex items-center justify-between">
                          <span
                            class="text-[10px] text-slate-500 dark:text-slate-400 font-sans uppercase font-bold tracking-wider"
                            >Raw Entry Payload</span
                          >
                          <button
                            @click="copyLogContent(log, idx)"
                            class="text-[10px] text-slate-500 hover:text-slate-800 dark:hover:text-slate-200 font-sans inline-flex items-center gap-1"
                          >
                            <Copy class="w-3 h-3 text-slate-400" />
                            <span>Copy Raw JSON</span>
                          </button>
                        </div>
                        <pre
                          class="bg-white dark:bg-[#080b11] p-3 rounded-lg border border-slate-200 dark:border-slate-800 text-[11px] text-slate-800 dark:text-slate-300 font-mono overflow-x-auto max-h-48 leading-relaxed"
                          >{{ JSON.stringify(log, null, 2) }}</pre>
                      </div>
                    </td>
                  </tr>
                </template>

                <!-- Empty State -->
                <tr v-if="systemLogs.length === 0" class="max-sm:block max-sm:px-4 max-sm:py-2">
                  <td
                    colspan="6"
                    class="p-8 text-center text-slate-400 dark:text-slate-500 font-sans text-xs max-sm:block max-sm:text-center"
                  >
                    No system log events matched your search or filters.
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- Footer Count -->
          <div
            class="px-4 py-2.5 bg-slate-50 dark:bg-[#1a202c]/60 border-t border-slate-200 dark:border-slate-800 flex items-center justify-between text-xs text-slate-500 dark:text-slate-400 font-sans"
          >
            <span>Showing {{ systemLogs.length }} log entries</span>
            <span>Buffer limit: {{ systemLogLimit }} (Total captured: {{ systemLogTotal }})</span>
          </div>
        </div>
      </div>
    </div>

    <!-- ============================================================= -->
    <!-- VIEW LOG MODAL (CONNECTED VIA WEBSOCKET) -->
    <!-- ============================================================= -->
    <div
      v-if="showLogModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/80 backdrop-blur-sm p-4 animate-in fade-in duration-150"
    >
      <div
        class="bg-[#11141c] border border-slate-700 rounded-2xl w-full max-w-4xl h-[75vh] flex flex-col shadow-2xl overflow-hidden font-mono"
      >
        <div class="p-3.5 bg-[#171a23] border-b border-slate-800 flex items-center justify-between text-xs font-sans">
          <div class="flex items-center gap-2.5">
            <Terminal class="w-4 h-4 text-brand-400" />
            <h3 class="font-bold text-white">{{ activeLogService?.name }}</h3>
            <span
              class="px-2 py-0.5 rounded bg-emerald-500/10 text-emerald-400 border border-emerald-500/30 text-[10px] font-mono"
            >
              LIVE WS STREAM
            </span>
          </div>
          <button
            @click="closeViewLogModal"
            class="text-slate-400 hover:text-white h-8 w-8 shrink-0 inline-flex items-center justify-center"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>

        <div
          id="service-log-viewport"
          class="flex-1 p-4 overflow-y-auto bg-[#090d16] text-xs space-y-1 select-text leading-relaxed"
        >
          <div
            v-for="(l, idx) in filteredServiceLogs"
            :key="idx"
            class="flex items-start gap-2 hover:bg-slate-900/60 p-0.5 rounded"
          >
            <span class="text-slate-600 text-[11px] shrink-0 select-none">
              {{ new Date(l.timestamp).toLocaleTimeString() }}
            </span>
            <span
              :class="[
                'px-1.5 py-0.2 rounded text-[9px] font-bold shrink-0 uppercase',
                l.level === 'ERROR'
                  ? 'bg-red-500/20 text-red-400'
                  : l.level === 'WARN'
                    ? 'bg-amber-500/20 text-amber-400'
                    : 'bg-emerald-500/20 text-emerald-400',
              ]"
            >
              {{ l.level }}
            </span>
            <span class="text-slate-200 break-all">{{ l.message }}</span>
          </div>
          <div v-if="filteredServiceLogs.length === 0" class="text-center py-12 text-slate-600 font-sans text-xs">
            No live log entries recorded for this service module.
          </div>
        </div>

        <div
          class="p-2.5 px-4 bg-[#141720] border-t border-slate-800 flex items-center justify-between text-xs text-slate-400 font-sans"
        >
          <span>Module: {{ activeLogService?.moduleKey }}</span>
          <button
            @click="closeViewLogModal"
            class="px-3 h-8 bg-slate-100 hover:bg-slate-200 dark:bg-slate-800 dark:hover:bg-slate-700 text-slate-700 hover:text-slate-900 dark:text-white rounded-lg border border-slate-300 dark:border-transparent font-medium transition cursor-pointer"
          >
            Close
          </button>
        </div>
      </div>
    </div>

    <!-- ============================================================= -->
    <!-- MODAL 1: ADD USER -->
    <!-- ============================================================= -->
    <div
      v-if="isUserModalOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4 animate-in fade-in duration-150"
    >
      <div
        class="bg-white dark:bg-[#1b1e26] border border-slate-200 dark:border-slate-800 rounded-2xl w-full max-w-md p-6 space-y-4 shadow-2xl"
      >
        <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-3">
          <div class="flex items-center gap-2">
            <UserPlus class="w-4 h-4 text-blue-500" />
            <h3 class="text-sm font-bold text-slate-900 dark:text-white">Create New Operator User</h3>
          </div>
          <button @click="isUserModalOpen = false" class="text-slate-400 hover:text-slate-200">
            <X class="w-4 h-4" />
          </button>
        </div>

        <div
          v-if="userErrorMsg"
          class="p-2.5 rounded-lg bg-red-500/10 border border-red-500/20 text-red-600 dark:text-red-400 text-xs flex items-center gap-2"
        >
          <AlertTriangle class="w-4 h-4 shrink-0" />
          <span>{{ userErrorMsg }}</span>
        </div>

        <form @submit.prevent="createUser" class="space-y-3.5 text-xs">
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Username</label>
            <input
              v-model="newUserForm.username"
              required
              placeholder="e.g. jdoe_ops"
              class="w-full bg-slate-50 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
            />
          </div>

          <div>
            <label
              class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold flex items-center justify-between"
            >
              <span>Email</span>
              <span class="text-[10px] text-slate-400 font-normal">Optional · needed for verification</span>
            </label>
            <input
              v-model="newUserForm.email"
              type="email"
              placeholder="user@example.com"
              class="w-full bg-slate-50 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
            />
          </div>

          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Password</label>
            <input
              v-model="newUserForm.password"
              type="password"
              required
              placeholder="Minimum 6 characters"
              class="w-full bg-slate-50 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
            />
          </div>

          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Assign System Role</label>
            <select
              v-model="newUserForm.role"
              class="w-full bg-slate-50 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-semibold focus:outline-none focus:border-blue-500"
            >
              <option v-for="r in roles" :key="r.id" :value="r.name">{{ r.name }} - {{ r.description }}</option>
            </select>
          </div>

          <div>
            <label class="flex items-center gap-2 cursor-pointer select-none pt-1">
              <input
                type="checkbox"
                v-model="newUserForm.forcePasswordChange"
                class="rounded border-slate-300 dark:border-slate-700 text-blue-600 focus:ring-0 cursor-pointer"
              />
              <span class="text-slate-700 dark:text-slate-300 font-medium text-xs">
                Require user to change password on next login
              </span>
            </label>
          </div>

          <div class="flex justify-end gap-2 pt-3 border-t border-slate-200 dark:border-slate-800">
            <button
              type="button"
              @click="isUserModalOpen = false"
              class="px-4 py-2 bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 rounded-lg hover:bg-slate-200 dark:hover:bg-slate-700 font-semibold cursor-pointer"
            >
              Cancel
            </button>
            <button
              type="submit"
              :disabled="userActionLoading"
              class="px-4 py-2 bg-blue-600 hover:bg-blue-500 text-white font-semibold rounded-lg flex items-center gap-1.5 transition cursor-pointer disabled:opacity-50"
            >
              <RotateCw v-if="userActionLoading" class="w-3.5 h-3.5 animate-spin" />
              <span>Create Account</span>
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- ============================================================= -->
    <!-- MODAL: EDIT USER -->
    <!-- ============================================================= -->
    <div
      v-if="isEditUserModalOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4 animate-in fade-in duration-150"
    >
      <div
        class="bg-white dark:bg-[#1b1e26] border border-slate-200 dark:border-slate-800 rounded-2xl w-full max-w-md p-6 space-y-4 shadow-2xl"
      >
        <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-3">
          <div class="flex items-center gap-2">
            <Edit3 class="w-4 h-4 text-blue-500" />
            <h3 class="text-sm font-bold text-slate-900 dark:text-white">Edit User Account</h3>
          </div>
          <button @click="isEditUserModalOpen = false" class="text-slate-400 hover:text-slate-200 cursor-pointer">
            <X class="w-4 h-4" />
          </button>
        </div>

        <div
          v-if="editUserErrorMsg"
          class="p-2.5 rounded-lg bg-rose-500/10 border border-rose-500/20 text-rose-600 dark:text-rose-400 text-xs flex items-center gap-2"
        >
          <AlertTriangle class="w-4 h-4 shrink-0" />
          <span>{{ editUserErrorMsg }}</span>
        </div>

        <form @submit.prevent="saveEditUser" class="space-y-3.5 text-xs">
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Username</label>
            <input
              v-model="editUserForm.username"
              required
              placeholder="e.g. jdoe_ops"
              class="w-full bg-slate-50 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
            />
          </div>

          <div>
            <label
              class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold flex items-center justify-between"
            >
              <span>Email</span>
              <span
                v-if="editingUser?.emailVerified && editingUser?.email === editUserForm.email"
                class="text-[10px] text-emerald-600 dark:text-emerald-400 font-normal"
                >Verified</span
              >
            </label>
            <input
              v-model="editUserForm.email"
              type="email"
              placeholder="user@example.com"
              class="w-full bg-slate-50 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
            />
          </div>

          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Assign System Role</label>
            <select
              v-model="editUserForm.role"
              :disabled="editingUser?.id === authStore.user?.id && editingUser?.role === 'ADMIN'"
              class="w-full bg-slate-50 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-semibold focus:outline-none focus:border-blue-500 disabled:opacity-50 cursor-pointer"
            >
              <option v-for="r in roles" :key="r.id" :value="r.name">{{ r.name }} - {{ r.description }}</option>
            </select>
            <p
              v-if="editingUser?.id === authStore.user?.id && editingUser?.role === 'ADMIN'"
              class="text-[10px] text-slate-400 mt-1 italic"
            >
              You cannot remove ADMIN privileges from your own account.
            </p>
          </div>

          <div class="border-t border-slate-200 dark:border-slate-800 pt-3 space-y-3">
            <div>
              <label
                class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold flex items-center justify-between"
              >
                <span>Reset Password</span>
                <span class="text-[10px] text-slate-400 font-normal">Leave blank to keep existing</span>
              </label>
              <input
                v-model="editUserForm.password"
                type="password"
                autocomplete="new-password"
                placeholder="Enter new password (min. 6 characters)"
                class="w-full bg-slate-50 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
              />
            </div>

            <div v-if="editUserForm.password">
              <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Confirm New Password</label>
              <input
                v-model="editUserForm.confirmPassword"
                type="password"
                autocomplete="new-password"
                placeholder="Re-enter new password"
                class="w-full bg-slate-50 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
              />
            </div>

            <div class="pt-1">
              <label class="flex items-center gap-2 cursor-pointer select-none">
                <input
                  type="checkbox"
                  v-model="editUserForm.forcePasswordChange"
                  class="rounded border-slate-300 dark:border-slate-700 text-blue-600 focus:ring-0 cursor-pointer"
                />
                <span class="text-slate-700 dark:text-slate-300 font-medium text-xs">
                  Require user to change password on next login
                </span>
              </label>
            </div>
          </div>

          <div class="flex justify-end gap-2 pt-3 border-t border-slate-200 dark:border-slate-800">
            <button
              type="button"
              @click="isEditUserModalOpen = false"
              class="px-4 py-2 bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 rounded-lg hover:bg-slate-200 dark:hover:bg-slate-700 font-semibold cursor-pointer"
            >
              Cancel
            </button>
            <button
              type="submit"
              :disabled="editUserLoading"
              class="px-4 py-2 bg-blue-600 hover:bg-blue-500 text-white font-semibold rounded-lg flex items-center gap-1.5 transition cursor-pointer disabled:opacity-50"
            >
              <RotateCw v-if="editUserLoading" class="w-3.5 h-3.5 animate-spin" />
              <span>Save Changes</span>
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- ============================================================= -->
    <!-- MODAL: DELETE USER CONFIRMATION (AGENTS.md Standard) -->
    <!-- ============================================================= -->
    <div
      v-if="userToDelete"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-sm shadow-2xl p-5 space-y-4 text-center"
      >
        <div class="w-12 h-12 rounded-full bg-rose-500/10 text-rose-500 flex items-center justify-center mx-auto">
          <Trash2 class="w-6 h-6" />
        </div>
        <div class="space-y-1">
          <h3 class="text-sm font-bold text-slate-900 dark:text-white">Delete User Account?</h3>
          <p class="text-xs text-slate-500 dark:text-slate-400">
            Are you sure you want to remove
            <strong class="text-slate-800 dark:text-slate-200">{{ userToDelete.username }}</strong>? This action cannot
            be undone.
          </p>
        </div>
        <div class="flex items-center justify-center gap-2 pt-2">
          <button
            @click="userToDelete = null"
            class="px-3 py-1.5 text-xs text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white cursor-pointer"
          >
            Cancel
          </button>
          <button
            @click="executeDeleteUser"
            :disabled="deletingUser"
            class="px-4 py-1.5 bg-rose-600 hover:bg-rose-500 text-white rounded-lg text-xs font-bold transition cursor-pointer disabled:opacity-50"
          >
            {{ deletingUser ? 'Deleting...' : 'Confirm Delete' }}
          </button>
        </div>
      </div>
    </div>

    <!-- ============================================================= -->
    <!-- MODAL 2: ROLE & GRANULAR PERMISSION MATRIX MODAL -->
    <!-- ============================================================= -->
    <div
      v-if="isRoleModalOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/75 backdrop-blur-sm p-4 overflow-y-auto animate-in fade-in duration-150"
    >
      <div
        class="bg-white dark:bg-[#1b1e26] border border-slate-200 dark:border-slate-800 rounded-2xl w-full max-w-2xl my-8 p-6 space-y-5 shadow-2xl flex flex-col max-h-[90vh]"
      >
        <!-- Modal Header -->
        <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-3 shrink-0">
          <div class="flex items-center gap-2.5">
            <div class="w-8 h-8 rounded-xl bg-purple-500/10 text-purple-500 flex items-center justify-center">
              <ShieldCheck class="w-5 h-5" />
            </div>
            <div>
              <h3 class="text-sm font-bold text-slate-900 dark:text-white">
                {{ editingRole ? `Configure Role: ${editingRole.name}` : 'Create New Custom Role' }}
              </h3>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                Grant or restrict access per feature with granular tiers: No Access, Read-Only, or Edit/Manage.
              </p>
            </div>
          </div>
          <button @click="isRoleModalOpen = false" class="text-slate-400 hover:text-slate-200">
            <X class="w-5 h-5" />
          </button>
        </div>

        <div
          v-if="roleErrorMsg"
          class="p-2.5 rounded-lg bg-red-500/10 border border-red-500/20 text-red-600 dark:text-red-400 text-xs flex items-center gap-2 shrink-0"
        >
          <AlertTriangle class="w-4 h-4 shrink-0" />
          <span>{{ roleErrorMsg }}</span>
        </div>

        <!-- Role Meta Info -->
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs shrink-0">
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Role Name</label>
            <input
              v-model="roleForm.name"
              :disabled="editingRole?.isDefault"
              required
              placeholder="e.g. AUDITOR, NETWORK_ADMIN"
              class="w-full bg-slate-50 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white font-mono font-bold uppercase focus:outline-none focus:border-purple-500 disabled:opacity-60"
            />
          </div>
          <div>
            <label class="block text-slate-700 dark:text-slate-300 mb-1 font-semibold">Description</label>
            <input
              v-model="roleForm.description"
              placeholder="Brief explanation of this role's purpose"
              class="w-full bg-slate-50 dark:bg-[#14161b] border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-slate-900 dark:text-white focus:outline-none focus:border-purple-500"
            />
          </div>
        </div>

        <!-- Superadmin Notice or Quick Presets -->
        <div
          v-if="editingRole?.name.toUpperCase() === 'ADMIN'"
          class="p-3 bg-purple-50 dark:bg-purple-500/10 border border-purple-200 dark:border-purple-500/30 rounded-xl text-xs text-purple-800 dark:text-purple-300 shrink-0"
        >
          <div class="flex items-center gap-2 font-bold mb-1">
            <Lock class="w-4 h-4 text-purple-500" />
            <span>Built-in Superadmin Profile</span>
          </div>
          <p class="text-[11px] leading-relaxed">
            The <strong>ADMIN</strong> role is the root system administrator and inherently holds unrestricted
            <strong>Edit / Manage</strong> permissions across all current and future features.
          </p>
        </div>

        <div
          v-else
          class="flex flex-wrap items-center justify-between gap-2 p-2.5 bg-slate-100 dark:bg-[#14161b] rounded-xl border border-slate-200 dark:border-slate-800 shrink-0"
        >
          <span class="text-[11px] font-semibold text-slate-600 dark:text-slate-400">Quick Batch Presets:</span>
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              @click="setAllPermissions('manage')"
              class="px-2.5 h-8 rounded-lg text-[10px] font-bold bg-emerald-100 hover:bg-emerald-200 dark:bg-emerald-500/20 dark:hover:bg-emerald-500/30 text-emerald-700 dark:text-emerald-300 transition"
            >
              Manage All
            </button>
            <button
              type="button"
              @click="setAllPermissions('read')"
              class="px-2.5 h-8 rounded-lg text-[10px] font-bold bg-sky-100 hover:bg-sky-200 dark:bg-sky-500/20 dark:hover:bg-sky-500/30 text-sky-700 dark:text-sky-300 transition"
            >
              Read Only All
            </button>
            <button
              type="button"
              @click="setAllPermissions('none')"
              class="px-2.5 h-8 rounded-lg text-[10px] font-bold bg-slate-200 hover:bg-slate-300 dark:bg-slate-800 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-300 transition"
            >
              No Access All
            </button>
          </div>
        </div>

        <!-- Scrollable Feature Matrix List -->
        <div class="overflow-y-auto pr-1 space-y-2.5 flex-1 min-h-[260px]">
          <div
            v-for="f in SYSTEM_FEATURES"
            :key="f.key"
            class="p-3 rounded-xl border transition flex flex-col sm:flex-row sm:items-center justify-between gap-3 bg-slate-50 dark:bg-[#151821] border-slate-200 dark:border-slate-800/80 hover:border-slate-300 dark:hover:border-slate-700"
          >
            <div class="flex items-start gap-3">
              <div
                class="w-8 h-8 rounded-lg bg-white dark:bg-[#1f232d] border border-slate-200 dark:border-slate-700 text-slate-400 flex items-center justify-center shrink-0 mt-0.5"
              >
                <component :is="f.icon" class="w-4 h-4" />
              </div>
              <div>
                <div class="font-bold text-slate-900 dark:text-white text-xs">{{ f.label }}</div>
                <div class="text-[11px] text-slate-500 dark:text-slate-400 leading-snug">{{ f.desc }}</div>
              </div>
            </div>

            <!-- 3-Segment Toggle Pill for Feature -->
            <div
              class="flex items-center rounded-lg p-0.5 bg-slate-200 dark:bg-[#0e1017] border border-slate-300 dark:border-slate-800 shrink-0 self-end sm:self-auto"
            >
              <!-- Tier 1: None -->
              <button
                type="button"
                @click="roleForm.permissions[f.key] = 'none'"
                :disabled="editingRole?.name.toUpperCase() === 'ADMIN'"
                :class="[
                  'px-2.5 h-8 rounded-md text-[10px] font-bold transition flex items-center gap-1',
                  (roleForm.permissions[f.key] || 'none') === 'none'
                    ? 'bg-slate-600 text-white shadow-sm'
                    : 'text-slate-500 hover:text-slate-700 dark:hover:text-slate-300',
                ]"
              >
                <X class="w-3 h-3" />
                <span>None</span>
              </button>

              <!-- Tier 2: Read Only -->
              <button
                type="button"
                @click="roleForm.permissions[f.key] = 'read'"
                :disabled="editingRole?.name.toUpperCase() === 'ADMIN'"
                :class="[
                  'px-2.5 h-8 rounded-md text-[10px] font-bold transition flex items-center gap-1',
                  roleForm.permissions[f.key] === 'read'
                    ? 'bg-sky-600 text-white shadow-sm'
                    : 'text-slate-500 hover:text-slate-700 dark:hover:text-slate-300',
                ]"
              >
                <Eye class="w-3 h-3" />
                <span>Read Only</span>
              </button>

              <!-- Tier 3: Edit / Manage -->
              <button
                type="button"
                @click="roleForm.permissions[f.key] = 'manage'"
                :disabled="editingRole?.name.toUpperCase() === 'ADMIN'"
                :class="[
                  'px-2.5 h-8 rounded-md text-[10px] font-bold transition flex items-center gap-1',
                  roleForm.permissions[f.key] === 'manage'
                    ? 'bg-emerald-600 text-white shadow-sm'
                    : 'text-slate-500 hover:text-slate-700 dark:hover:text-slate-300',
                ]"
              >
                <Check class="w-3 h-3" />
                <span>Edit / Manage</span>
              </button>
            </div>
          </div>
        </div>

        <!-- Modal Footer -->
        <div class="flex items-center justify-between pt-3 border-t border-slate-200 dark:border-slate-800 shrink-0">
          <div class="text-[11px] text-slate-500 font-mono">Permissions active immediately on save</div>
          <div class="flex items-center gap-2">
            <button
              type="button"
              @click="isRoleModalOpen = false"
              class="px-4 py-2 bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 rounded-lg hover:bg-slate-200 dark:hover:bg-slate-700 text-xs font-semibold"
            >
              Cancel
            </button>
            <button
              type="button"
              @click="saveRole"
              :disabled="roleActionLoading"
              class="px-5 py-2 bg-purple-600 hover:bg-purple-500 text-white text-xs font-semibold rounded-lg flex items-center gap-1.5 transition disabled:opacity-50 shadow-sm"
            >
              <RotateCw v-if="roleActionLoading" class="w-3.5 h-3.5 animate-spin" />
              <span>Save Role & Permissions</span>
            </button>
          </div>
        </div>
      </div>
    </div>
    <!-- ============================================================= -->
    <!-- SERVICE THREADS CONCURRENCY TUNING MODAL                      -->
    <!-- ============================================================= -->
    <div
      v-if="showThreadModal"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-2xl shadow-2xl p-6 space-y-5 text-left max-h-[90vh] flex flex-col"
      >
        <!-- Modal Header -->
        <div class="flex items-center justify-between border-b border-slate-200 dark:border-slate-800 pb-3 shrink-0">
          <div>
            <h3 class="text-sm font-bold text-slate-900 dark:text-white flex items-center gap-2">
              <SlidersHorizontal class="w-4 h-4 text-slate-500 dark:text-slate-400" />
              <span>Service Concurrency & Thread Tuning</span>
            </h3>
            <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              Customize parallel goroutine worker threads for each background daemon to optimize performance.
            </p>
          </div>
          <button
            @click="showThreadModal = false"
            class="h-8 w-8 shrink-0 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 rounded-lg hover:bg-slate-100 dark:hover:bg-slate-800 transition cursor-pointer inline-flex items-center justify-center"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>

        <!-- Notification Banner inside modal -->
        <div
          v-if="threadNotification"
          :class="[
            'p-3 rounded-lg text-xs font-mono border',
            threadNotification.success
              ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-600 dark:text-emerald-400'
              : 'bg-rose-500/10 border-rose-500/30 text-rose-600 dark:text-rose-400',
          ]"
        >
          {{ threadNotification.message }}
        </div>

        <!-- Service Threads Form Grid (Scrollable) -->
        <div class="overflow-y-auto space-y-3 pr-1 flex-1">
          <!-- Item 1: ICMP Ping Sweep -->
          <div
            class="flex items-center justify-between p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-[#151926]"
          >
            <div>
              <p class="text-xs font-bold text-slate-900 dark:text-white">Network Server (ICMP Ping Sweep)</p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                Parallel ping workers across subnets & hosts (Recommended: 20, Range: 5–100)
              </p>
            </div>
            <div class="flex items-center gap-2">
              <input
                v-model.number="serviceThreads.icmpPing"
                type="number"
                min="1"
                max="100"
                class="w-20 bg-white dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-center font-mono text-xs text-slate-900 dark:text-white font-bold"
              />
              <span class="text-[11px] text-slate-400">threads</span>
            </div>
          </div>

          <!-- Item 2: SSH Telemetry Server -->
          <div
            class="flex items-center justify-between p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-[#151926]"
          >
            <div>
              <p class="text-xs font-bold text-slate-900 dark:text-white">SSH Telemetry Server (Agentless Poller)</p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                Concurrent SSH metrics handshakes per polling cycle (Recommended: 10, Range: 2–50)
              </p>
            </div>
            <div class="flex items-center gap-2">
              <input
                v-model.number="serviceThreads.sshTelemetry"
                type="number"
                min="1"
                max="50"
                class="w-20 bg-white dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-center font-mono text-xs text-slate-900 dark:text-white font-bold"
              />
              <span class="text-[11px] text-slate-400">threads</span>
            </div>
          </div>

          <!-- Item 3: Prometheus & PromQL Collector -->
          <div
            class="flex items-center justify-between p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-[#151926]"
          >
            <div>
              <p class="text-xs font-bold text-slate-900 dark:text-white">Prometheus & PromQL Collector</p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                Parallel HTTP metric scrapers for node exporters (Recommended: 8, Range: 2–30)
              </p>
            </div>
            <div class="flex items-center gap-2">
              <input
                v-model.number="serviceThreads.prometheus"
                type="number"
                min="1"
                max="30"
                class="w-20 bg-white dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-center font-mono text-xs text-slate-900 dark:text-white font-bold"
              />
              <span class="text-[11px] text-slate-400">threads</span>
            </div>
          </div>

          <!-- Item 4: Heavy Background Worker Pool -->
          <div
            class="flex items-center justify-between p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-[#151926]"
          >
            <div>
              <p class="text-xs font-bold text-slate-900 dark:text-white">Heavy Background Worker Pool</p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                Goroutine workers for async batch tasks, imports, & reports (Recommended: 10, Range: 2–50)
              </p>
            </div>
            <div class="flex items-center gap-2">
              <input
                v-model.number="serviceThreads.workerPool"
                type="number"
                min="1"
                max="50"
                class="w-20 bg-white dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-center font-mono text-xs text-slate-900 dark:text-white font-bold"
              />
              <span class="text-[11px] text-slate-400">threads</span>
            </div>
          </div>

          <!-- Item 5: IPAM Network Scanner -->
          <div
            class="flex items-center justify-between p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-[#151926]"
          >
            <div>
              <p class="text-xs font-bold text-slate-900 dark:text-white">
                IPAM Network Scanner (IP Allocation & Discovery)
              </p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                Parallel subnet IP allocation & ping scanner (Recommended: 30, Range: 5–100)
              </p>
            </div>
            <div class="flex items-center gap-2">
              <input
                v-model.number="serviceThreads.ipam"
                type="number"
                min="5"
                max="100"
                class="w-20 bg-white dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-center font-mono text-xs text-slate-900 dark:text-white font-bold"
              />
              <span class="text-[11px] text-slate-400">threads</span>
            </div>
          </div>

          <!-- Item 6: Discovery Server -->
          <div
            class="flex items-center justify-between p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-[#151926]"
          >
            <div>
              <p class="text-xs font-bold text-slate-900 dark:text-white">
                Network Topology & Device Discovery Server (ARP)
              </p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                Topology discovery and ARP scanner (Recommended: 5, Range: 2–20)
              </p>
            </div>
            <div class="flex items-center gap-2">
              <input
                v-model.number="serviceThreads.discovery"
                type="number"
                min="1"
                max="20"
                class="w-20 bg-white dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-center font-mono text-xs text-slate-900 dark:text-white font-bold"
              />
              <span class="text-[11px] text-slate-400">threads</span>
            </div>
          </div>

          <!-- Item 7: Alert & Notification Server -->
          <div
            class="flex items-center justify-between p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-[#151926]"
          >
            <div>
              <p class="text-xs font-bold text-slate-900 dark:text-white">Alert & Notification Server</p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                Concurrent webhook notification dispatchers (Recommended: 4, Range: 1–20)
              </p>
            </div>
            <div class="flex items-center gap-2">
              <input
                v-model.number="serviceThreads.alert"
                type="number"
                min="1"
                max="20"
                class="w-20 bg-white dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-center font-mono text-xs text-slate-900 dark:text-white font-bold"
              />
              <span class="text-[11px] text-slate-400">threads</span>
            </div>
          </div>

          <!-- Item 8: SNMP Trap & Poller Server -->
          <div
            class="flex items-center justify-between p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-[#151926]"
          >
            <div>
              <p class="text-xs font-bold text-slate-900 dark:text-white">SNMP Trap & Poller Server</p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                SNMP OID bulk queries & trap processor (Recommended: 4, Range: 1–20)
              </p>
            </div>
            <div class="flex items-center gap-2">
              <input
                v-model.number="serviceThreads.snmp"
                type="number"
                min="1"
                max="20"
                class="w-20 bg-white dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-center font-mono text-xs text-slate-900 dark:text-white font-bold"
              />
              <span class="text-[11px] text-slate-400">threads</span>
            </div>
          </div>

          <!-- Item 9: Event & Scheduler Server (Cron) -->
          <div
            class="flex items-center justify-between p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-[#151926]"
          >
            <div>
              <p class="text-xs font-bold text-slate-900 dark:text-white">Event & Scheduler Server (Cron)</p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                Scheduled task dispatcher concurrency (Recommended: 4, Range: 1–10)
              </p>
            </div>
            <div class="flex items-center gap-2">
              <input
                v-model.number="serviceThreads.cron"
                type="number"
                min="1"
                max="10"
                class="w-20 bg-white dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-center font-mono text-xs text-slate-900 dark:text-white font-bold"
              />
              <span class="text-[11px] text-slate-400">threads</span>
            </div>
          </div>

          <!-- Item 10: Data Server (OpenSearch Poller) -->
          <div
            class="flex items-center justify-between p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-[#151926]"
          >
            <div>
              <p class="text-xs font-bold text-slate-900 dark:text-white">Data Server (OpenSearch Poller)</p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                OpenSearch cluster health & node metric pollers (Recommended: 5, Range: 1–20)
              </p>
            </div>
            <div class="flex items-center gap-2">
              <input
                v-model.number="serviceThreads.openSearch"
                type="number"
                min="1"
                max="20"
                class="w-20 bg-white dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-center font-mono text-xs text-slate-900 dark:text-white font-bold"
              />
              <span class="text-[11px] text-slate-400">threads</span>
            </div>
          </div>

          <!-- Item 11: Backup & Restore Engine -->
          <div
            class="flex items-center justify-between p-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-slate-50/50 dark:bg-[#151926]"
          >
            <div>
              <p class="text-xs font-bold text-slate-900 dark:text-white">
                Backup & Restore Engine (Databases & Docker Containers)
              </p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                Concurrent dump & snapshot executions (Recommended: 2, Range: 1–5)
              </p>
            </div>
            <div class="flex items-center gap-2">
              <input
                v-model.number="serviceThreads.backup"
                type="number"
                min="1"
                max="5"
                class="w-20 bg-white dark:bg-[#0f1219] border border-slate-300 dark:border-slate-700 rounded-lg px-2.5 py-1 text-center font-mono text-xs text-slate-900 dark:text-white font-bold"
              />
              <span class="text-[11px] text-slate-400">threads</span>
            </div>
          </div>
        </div>

        <!-- Modal Footer -->
        <div class="flex items-center justify-between pt-3 border-t border-slate-200 dark:border-slate-800 shrink-0">
          <button
            type="button"
            @click="resetThreadDefaults"
            class="px-3 py-1.5 text-xs text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white hover:bg-slate-100 dark:hover:bg-slate-800 rounded-lg transition cursor-pointer"
          >
            Reset Defaults
          </button>
          <div class="flex items-center gap-2">
            <button
              type="button"
              @click="showThreadModal = false"
              class="px-3 py-1.5 text-xs text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white cursor-pointer"
            >
              Cancel
            </button>
            <button
              type="button"
              @click="saveThreadConfig"
              :disabled="savingThreads"
              class="px-4 py-1.5 bg-[#4274D9] hover:bg-[#3461c2] text-white rounded-lg text-xs font-bold transition cursor-pointer disabled:opacity-50"
            >
              {{ savingThreads ? 'Applying...' : 'Apply Threads' }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- ============================================================= -->
    <!-- SERVICE DETAILS & PURPOSE INFO MODAL                          -->
    <!-- ============================================================= -->
    <div
      v-if="showServiceInfoModal && selectedServiceDoc && selectedServiceItem"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    >
      <div
        class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-xl shadow-2xl p-6 space-y-5 text-left max-h-[90vh] flex flex-col"
      >
        <!-- Modal Header -->
        <div class="flex items-start justify-between border-b border-slate-200 dark:border-slate-800 pb-3 shrink-0">
          <div>
            <div class="flex items-center gap-2">
              <span
                class="px-2 py-0.5 rounded text-[10px] font-bold uppercase tracking-wider bg-blue-50 dark:bg-blue-500/10 text-blue-700 dark:text-blue-400 border border-blue-200 dark:border-blue-500/30"
              >
                {{ selectedServiceDoc.category }}
              </span>
              <span
                class="px-2 py-0.5 rounded text-[10px] font-bold uppercase tracking-wider bg-emerald-50 dark:bg-emerald-500/10 text-emerald-700 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-500/30"
              >
                Active Daemon
              </span>
            </div>
            <h3 class="text-base font-bold text-slate-900 dark:text-white mt-1.5 tracking-tight">
              {{ selectedServiceDoc.title }}
            </h3>
          </div>
          <button
            @click="showServiceInfoModal = false"
            class="h-8 w-8 shrink-0 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 rounded-lg hover:bg-slate-100 dark:hover:bg-slate-800 transition cursor-pointer inline-flex items-center justify-center"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>

        <!-- Modal Body (Scrollable) -->
        <div class="overflow-y-auto space-y-4 pr-1 text-xs flex-1">
          <!-- 1. Purpose & Functional Role -->
          <div class="space-y-1.5">
            <h4 class="font-bold text-slate-800 dark:text-slate-200 uppercase text-[11px] tracking-wider">
              Service Purpose & Role
            </h4>
            <p
              class="text-slate-600 dark:text-slate-300 leading-relaxed bg-slate-50 dark:bg-[#151926] p-3 rounded-xl border border-slate-200/80 dark:border-slate-800"
            >
              {{ selectedServiceDoc.purpose }}
            </p>
          </div>

          <!-- 2. Key Features -->
          <div class="space-y-2">
            <h4 class="font-bold text-slate-800 dark:text-slate-200 uppercase text-[11px] tracking-wider">
              Key Features & Capabilities
            </h4>
            <ul class="space-y-1.5 pl-1">
              <li
                v-for="(feat, fIdx) in selectedServiceDoc.features"
                :key="fIdx"
                class="flex items-start gap-2 text-slate-600 dark:text-slate-300"
              >
                <CheckCircle2 class="w-4 h-4 text-emerald-500 shrink-0 mt-0.5" />
                <span>{{ feat }}</span>
              </li>
            </ul>
          </div>

          <!-- 3. Technical Architecture & Protocols -->
          <div class="space-y-1.5">
            <h4 class="font-bold text-slate-800 dark:text-slate-200 uppercase text-[11px] tracking-wider">
              Technical Architecture
            </h4>
            <div
              class="p-3 rounded-xl bg-slate-50 dark:bg-[#151926] border border-slate-200/80 dark:border-slate-800 text-slate-600 dark:text-slate-300 font-mono text-[11px]"
            >
              {{ selectedServiceDoc.architecture }}
            </div>
          </div>

          <!-- 4. Connected HCP Modules & Concurrency Thread -->
          <div class="grid grid-cols-2 gap-3 pt-1">
            <div
              class="p-3 rounded-xl bg-slate-50 dark:bg-[#151926] border border-slate-200/80 dark:border-slate-800 space-y-1"
            >
              <p class="text-[10px] font-semibold text-slate-400 uppercase">Concurrency / Threads</p>
              <p class="text-xs font-bold font-mono text-slate-900 dark:text-white">
                {{ selectedServiceItem.threads }} Threads ({{ selectedServiceItem.queued }} queued)
              </p>
            </div>
            <div
              class="p-3 rounded-xl bg-slate-50 dark:bg-[#151926] border border-slate-200/80 dark:border-slate-800 space-y-1"
            >
              <p class="text-[10px] font-semibold text-slate-400 uppercase">Connected HCP Modules</p>
              <div class="flex flex-wrap gap-1">
                <span
                  v-for="(mod, mIdx) in selectedServiceDoc.connectedModules"
                  :key="mIdx"
                  class="px-1.5 py-0.5 rounded bg-slate-200/60 dark:bg-slate-800 text-[10px] text-slate-700 dark:text-slate-300 font-medium"
                >
                  {{ mod }}
                </span>
              </div>
            </div>
          </div>
        </div>

        <!-- Modal Footer -->
        <div class="flex items-center justify-end pt-3 border-t border-slate-200 dark:border-slate-800 shrink-0">
          <button
            type="button"
            @click="showServiceInfoModal = false"
            class="px-4 py-1.5 bg-[#4274D9] hover:bg-[#3461c2] text-white rounded-lg text-xs font-bold transition cursor-pointer"
          >
            Close
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

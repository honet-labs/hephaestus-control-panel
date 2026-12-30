<script setup lang="ts">
import { ref, onMounted, onUnmounted, computed } from 'vue';
import { useRouter } from 'vue-router';
import { useAuthStore } from '../stores/auth';
import { canReadAppServices } from '../lib/appServices';
import {
  Terminal,
  Network,
  Database,
  Search,
  Radio,
  Server,
  Activity,
  ListTree,
  Settings,
  FileText,
  Sliders,
  ExternalLink,
  Link2,
  Boxes,
  Shield,
  AlertTriangle,
  Layers,
} from 'lucide-vue-next';

const isOpen = ref(false);
const searchQuery = ref('');
const router = useRouter();
const authStore = useAuthStore();

const items = [
  { name: 'Overview', icon: Activity, route: '/', feature: 'dashboard' },
  { name: 'App Library', icon: Boxes, action: 'open_app_library', feature: 'dashboard' },
  { name: 'Connections', icon: Link2, route: '/connections', feature: 'connections' },
  { name: 'Inventory Server/VPS', icon: Server, route: '/inventory-server', feature: 'server_inventory' },
  {
    name: 'Infrastructure / Server / Remote Server (SSH)',
    icon: Terminal,
    route: '/remote-server',
    newTab: true,
    feature: 'remote_servers',
  },
  { name: 'App Services', icon: Layers, route: '/app-services', feature: 'app-services' },
  {
    name: 'Management Container',
    icon: Boxes,
    route: '/infrastructure/containers',
    newTab: true,
    feature: 'infrastructure',
  },
  { name: 'Network Topology', icon: Network, route: '/network-topology', newTab: true, feature: 'network_topology' },
  { name: 'IP Address Management', icon: Network, route: '/ipam', feature: 'ipam' },
  {
    name: 'App Services / Data Prepper Pipelines',
    icon: Sliders,
    route: '/dataprepper-config',
    feature: 'dataprepper_config',
  },
  {
    name: 'App Services / Prometheus Config',
    icon: Sliders,
    route: '/prometheus-config',
    feature: 'prometheus_config',
  },
  { name: 'App Services / HAProxy Config', icon: Sliders, route: '/haproxy-config', feature: 'haproxy_config' },
  { name: 'App Services / WireGuard VPN', icon: Shield, route: '/wireguard-vpn', feature: 'wireguard_vpn' },
  {
    name: 'App Services / OpenTelemetry Config',
    icon: Radio,
    route: '/opentelemetry-config',
    feature: 'opentelemetry_config',
  },
  {
    name: 'App Services / OpenTelemetry Visual Config',
    icon: Radio,
    route: '/opentelemetry-visual',
    feature: 'opentelemetry_config',
  },
  { name: 'SNMP Browser', icon: Radio, route: '/snmp', feature: 'snmp' },
  { name: 'Grok Debugger', icon: ListTree, route: '/grok-debugger', feature: 'grok_debugger' },
  { name: 'Backup Manager', icon: Database, route: '/backup', feature: 'backup' },
  { name: 'Events & Alerts', icon: AlertTriangle, route: '/events', feature: 'events' },
  { name: 'Vaultwarden', icon: Shield, route: '/security/vaultwarden', newTab: true, feature: 'security' },
  { name: 'Status Pages', icon: Activity, route: '/status-pages', feature: 'status_pages' },
  { name: 'Monitoring Instance', icon: Server, route: '/monitoring-instance', feature: 'monitoring_instances' },
  {
    name: 'App Services / OpenSearch',
    icon: Search,
    route: '/opensearch-cluster',
    newTab: true,
    feature: 'opensearch',
  },
  { name: 'Slide Show', icon: Activity, route: '/slideshow', feature: 'slideshow' },
  { name: 'Visual Reports', icon: FileText, route: '/reports', feature: 'reports' },
  { name: 'Raw Data Report', icon: FileText, route: '/reports/raw', feature: 'reports' },
  { name: 'System Settings', icon: Settings, route: '/settings', feature: 'settings' },
];

const filteredItems = computed(() => {
  const allowed = items.filter((item) => {
    if (item.feature === 'app-services') return canReadAppServices((feature) => authStore.can(feature, 'read'));
    if (item.feature === 'settings') {
      return authStore.can('settings', 'read') || authStore.user?.role?.toUpperCase() === 'ADMIN';
    }
    if (item.feature === 'server_inventory') {
      return (
        authStore.can('server_inventory', 'read') ||
        authStore.can('connections', 'read') ||
        authStore.can('infrastructure', 'read')
      );
    }
    if (item.feature === 'events') {
      return authStore.can('events', 'read') || authStore.can('monitoring_instances', 'read');
    }
    return authStore.can(item.feature, 'read');
  });

  if (!searchQuery.value) return allowed;
  return allowed.filter((item) => item.name.toLowerCase().includes(searchQuery.value.toLowerCase()));
});

const navigate = (item: any) => {
  isOpen.value = false;
  searchQuery.value = '';
  if (item.action === 'open_app_library') {
    window.dispatchEvent(new CustomEvent('open-app-library'));
    return;
  }
  if (item.newTab) {
    window.open(item.route, '_blank');
  } else {
    router.push(item.route);
  }
};

const handleKeyDown = (e: KeyboardEvent) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    isOpen.value = !isOpen.value;
  }
  if (e.key === 'Escape' && isOpen.value) {
    isOpen.value = false;
  }
};

onMounted(() => {
  window.addEventListener('keydown', handleKeyDown);
});

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeyDown);
});
</script>

<template>
  <div
    v-if="isOpen"
    class="fixed inset-0 z-50 flex items-start justify-center px-3.5 pt-12 sm:pt-24 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm"
  >
    <div
      class="w-full max-w-xl max-h-[80dvh] overflow-y-auto bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-xl shadow-2xl animate-in fade-in zoom-in-95 duration-150"
    >
      <!-- Search Input -->
      <div class="flex items-center px-4 py-3 border-b border-slate-200 dark:border-slate-800">
        <Search class="w-5 h-5 text-slate-400 mr-3 shrink-0" />
        <input
          v-model="searchQuery"
          type="text"
          placeholder="Search tools, servers, topologies... (Press ESC to close)"
          class="w-full bg-transparent text-slate-900 dark:text-slate-100 placeholder-slate-400 dark:placeholder-slate-500 focus:outline-none text-sm"
          autofocus
        />
        <kbd
          class="px-2 py-0.5 text-xs bg-slate-100 dark:bg-slate-800 text-slate-500 dark:text-slate-400 border border-slate-200 dark:border-slate-700 rounded"
          >ESC</kbd
        >
      </div>

      <!-- Results List -->
      <div class="max-h-80 overflow-y-auto p-2">
        <button
          v-for="item in filteredItems"
          :key="item.name"
          @click="navigate(item)"
          class="w-full flex items-center justify-between px-3 py-2.5 rounded-lg text-sm text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-slate-900 dark:hover:text-white transition group text-left"
        >
          <div class="flex items-center">
            <component
              :is="item.icon"
              class="w-4 h-4 mr-3 text-slate-400 group-hover:text-slate-600 dark:group-hover:text-slate-300 transition"
            />
            <span>{{ item.name }}</span>
          </div>
          <ExternalLink
            v-if="item.newTab"
            class="w-3.5 h-3.5 text-slate-400 dark:text-slate-500 group-hover:text-slate-700 dark:group-hover:text-slate-300 transition"
          />
        </button>
        <div v-if="filteredItems.length === 0" class="py-8 text-center text-sm text-slate-500 dark:text-slate-400">
          No matching modules found
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue';
import axios from '@/lib/api';
import { useAuthStore } from '../stores/auth';
import InfoButton from '../components/InfoButton.vue';
import {
  Database,
  Terminal,
  Link2,
  ExternalLink,
  ArrowRight,
  RefreshCw,
  CheckCircle2,
  AlertTriangle,
} from 'lucide-vue-next';

const authStore = useAuthStore();

interface ServiceCount {
  total: number;
  running: number;
  warning: number;
  stopped: number;
}

const serviceStats = ref<ServiceCount>({
  total: 11,
  running: 11,
  warning: 0,
  stopped: 0,
});

const backupHistory = ref<any[]>([]);
const loading = ref(false);

interface EventSummaryData {
  totalActive?: number;
  criticalCount?: number;
  warningCount?: number;
  infoCount?: number;
}
const eventSummary = ref<EventSummaryData | null>(null);

const totalActiveCount = computed(() => {
  if (!eventSummary.value) return 0;
  if (typeof eventSummary.value.totalActive === 'number') {
    return eventSummary.value.totalActive;
  }
  return (eventSummary.value.criticalCount || 0) + (eventSummary.value.warningCount || 0);
});

const fetchDashboardData = async () => {
  if (!authStore.can('backup', 'read')) {
    backupHistory.value = [];
    return;
  }
  loading.value = true;
  try {
    const backupRes = await axios.get('/api/v1/backup/history?limit=10').catch(() => null);
    if (backupRes && backupRes.data && backupRes.data.success) {
      backupHistory.value = backupRes.data.data.history || [];
    }
  } catch (err) {
    console.error('Failed to fetch dashboard backup data:', err);
  } finally {
    loading.value = false;
  }
};

const fetchServiceStats = async () => {
  try {
    const res = await axios.get('/api/v1/services').catch(() => null);
    if (res && res.data && res.data.success && Array.isArray(res.data.data)) {
      const list = res.data.data;
      const total = list.length || 11;
      const running = list.filter((s: any) => s.status === 'running').length;
      const warning = list.filter((s: any) => s.status === 'warning').length;
      const stopped = list.filter((s: any) => s.status === 'stopped').length;
      serviceStats.value = { total, running, warning, stopped };
    }
  } catch (_) {}
};

const fetchEventSummary = async () => {
  try {
    const res = await axios.get('/api/v1/events/summary').catch(() => null);
    if (res && res.data && res.data.success) {
      eventSummary.value = res.data.data;
    }
  } catch (_) {}
};

onMounted(() => {
  fetchDashboardData();
  fetchServiceStats();
  fetchEventSummary();
});
</script>

<template>
  <div class="space-y-6 font-sans max-w-7xl mx-auto">
    <!-- Header -->
    <div
      class="flex flex-col lg:flex-row lg:items-center md:justify-between gap-3 border-b border-slate-200 dark:border-[#1b2234] pb-4"
    >
      <div>
        <div class="flex items-center gap-2">
          <InfoButton
            title="System Overview"
            description="Quick actions, background services health, and recent database backups."
          />
          <h1 class="text-xl font-bold text-slate-900 dark:text-white tracking-tight">System Overview</h1>
        </div>
        <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
          Quick actions, background services health, and recent database backups.
        </p>
      </div>
    </div>

    <!-- Status Service Summary Card -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <router-link
        to="/settings?tab=services"
        class="p-4 rounded-xl bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] transition group space-y-2 block"
        :class="[
          serviceStats.running === serviceStats.total
            ? 'hover:border-emerald-500/60'
            : 'border-amber-400 dark:border-amber-600/50 hover:border-amber-600',
        ]"
      >
        <div class="flex items-center justify-between text-slate-500 dark:text-slate-400">
          <span class="text-xs font-semibold text-slate-700 dark:text-[#D0E7E6]">Status Service</span>
          <CheckCircle2 v-if="serviceStats.running === serviceStats.total" class="w-4 h-4 text-emerald-500" />
          <AlertTriangle v-else class="w-4 h-4 text-amber-500" />
        </div>

        <div class="flex items-baseline gap-2">
          <span
            class="text-2xl font-bold font-mono tracking-tight"
            :class="serviceStats.running === serviceStats.total ? 'text-emerald-500' : 'text-amber-500'"
          >
            {{ serviceStats.running }}/{{ serviceStats.total }}
          </span>
          <span
            class="text-xs font-medium"
            :class="serviceStats.running === serviceStats.total ? 'text-emerald-500' : 'text-amber-500'"
          >
            {{
              serviceStats.running === serviceStats.total
                ? 'Active (100%)'
                : `${serviceStats.total - serviceStats.running} Inactive`
            }}
          </span>
        </div>

        <p class="text-[11px] text-slate-500 dark:text-slate-400">
          {{
            serviceStats.running === serviceStats.total
              ? 'Normal telemetry heartbeat verified'
              : `${serviceStats.total - serviceStats.running} service(s) stopped or degraded`
          }}
        </p>
      </router-link>

      <!-- Operational Events & Alerts Summary Card -->
      <router-link
        v-if="authStore.can('events', 'read') || authStore.can('monitoring_instances', 'read')"
        to="/events"
        class="p-4 rounded-xl bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] transition group space-y-2 block"
        :class="[
          !eventSummary || totalActiveCount === 0
            ? 'hover:border-emerald-500/60'
            : (eventSummary.criticalCount || 0) > 0
              ? 'border-rose-400 dark:border-rose-600/50 hover:border-rose-600'
              : 'border-amber-400 dark:border-amber-600/50 hover:border-amber-600',
        ]"
      >
        <div class="flex items-center justify-between text-slate-500 dark:text-slate-400">
          <span class="text-xs font-semibold text-slate-700 dark:text-[#D0E7E6]">Active Incidents</span>
          <CheckCircle2 v-if="!eventSummary || totalActiveCount === 0" class="w-4 h-4 text-emerald-500" />
          <AlertTriangle v-else-if="(eventSummary.criticalCount || 0) > 0" class="w-4 h-4 text-rose-500" />
          <AlertTriangle v-else class="w-4 h-4 text-amber-500" />
        </div>

        <div class="flex items-baseline gap-2">
          <span
            class="text-2xl font-bold font-mono tracking-tight"
            :class="[
              !eventSummary || totalActiveCount === 0
                ? 'text-emerald-500'
                : (eventSummary.criticalCount || 0) > 0
                  ? 'text-rose-500'
                  : 'text-amber-500',
            ]"
          >
            {{ totalActiveCount }}
          </span>
          <span
            class="text-xs font-medium"
            :class="[
              !eventSummary || totalActiveCount === 0
                ? 'text-emerald-500'
                : (eventSummary.criticalCount || 0) > 0
                  ? 'text-rose-500'
                  : 'text-amber-500',
            ]"
          >
            {{
              !eventSummary || totalActiveCount === 0
                ? 'All Systems Healthy'
                : `${eventSummary.criticalCount || 0} Critical, ${eventSummary.warningCount || 0} Warning`
            }}
          </span>
        </div>

        <p class="text-[11px] text-slate-500 dark:text-slate-400">
          {{
            !eventSummary || totalActiveCount === 0
              ? 'No active issues across instances, docker, opensearch, or backup'
              : 'Click to review active alerts and operational events'
          }}
        </p>
      </router-link>
    </div>

    <!-- QUICK ACTIONS (Dedicated Options) -->
    <div
      v-if="
        authStore.can('remote_servers', 'read') ||
        authStore.can('connections', 'read') ||
        authStore.can('backup', 'read')
      "
      class="space-y-3"
    >
      <h2 class="text-xs font-bold text-blue-800 dark:text-[#95CCDD] uppercase tracking-wider">Quick Actions</h2>
      <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
        <!-- Action 1: Remote Server -->
        <a
          v-if="authStore.can('remote_servers', 'read')"
          href="/remote-server"
          target="_blank"
          class="p-5 rounded-xl bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] hover:border-blue-400 dark:hover:border-[#4274D9]/60 hover:bg-slate-50 dark:hover:bg-[#121724] transition group flex flex-col justify-between"
        >
          <div class="space-y-3">
            <div
              class="w-10 h-10 rounded-xl bg-blue-50 dark:bg-[#141b2d] border border-blue-200 dark:border-[#293681] flex items-center justify-center text-blue-600 dark:text-[#95CCDD] group-hover:text-blue-700 dark:group-hover:text-white transition"
            >
              <Terminal class="w-5 h-5" />
            </div>
            <div>
              <h3 class="text-sm font-bold text-slate-900 dark:text-white flex items-center gap-1.5">
                <span>Remote Server</span>
                <ExternalLink
                  class="w-3.5 h-3.5 text-slate-400 group-hover:text-blue-600 dark:group-hover:text-[#95CCDD] transition"
                />
              </h3>
              <p class="text-xs text-slate-600 dark:text-slate-400 mt-1 leading-relaxed">
                SSH remote terminal, system resource telemetry, and bidirectional SFTP file transfer.
              </p>
            </div>
          </div>
          <div
            class="pt-4 mt-2 border-t border-slate-200 dark:border-[#1b2234] flex items-center justify-between text-xs font-semibold text-blue-700 dark:text-[#95CCDD]"
          >
            <span>Launch Remote Console</span>
            <ArrowRight class="w-3.5 h-3.5 group-hover:translate-x-1 transition" />
          </div>
        </a>

        <!-- Action 2: Add Connections -->
        <router-link
          v-if="authStore.can('connections', 'read')"
          to="/connections"
          class="p-5 rounded-xl bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] hover:border-blue-400 dark:hover:border-[#4274D9]/60 hover:bg-slate-50 dark:hover:bg-[#121724] transition group flex flex-col justify-between"
        >
          <div class="space-y-3">
            <div
              class="w-10 h-10 rounded-xl bg-blue-50 dark:bg-[#141b2d] border border-blue-200 dark:border-[#293681] flex items-center justify-center text-blue-600 dark:text-[#4274D9] group-hover:text-blue-700 dark:group-hover:text-[#95CCDD] transition"
            >
              <Link2 class="w-5 h-5" />
            </div>
            <div>
              <h3 class="text-sm font-bold text-slate-900 dark:text-white">Add Connections</h3>
              <p class="text-xs text-slate-600 dark:text-slate-400 mt-1 leading-relaxed">
                Register Grafana Core API, Prometheus SSH servers, and OpenSearch cluster endpoints.
              </p>
            </div>
          </div>
          <div
            class="pt-4 mt-2 border-t border-slate-200 dark:border-[#1b2234] flex items-center justify-between text-xs font-semibold text-blue-700 dark:text-[#95CCDD]"
          >
            <span>Manage Integrations</span>
            <ArrowRight class="w-3.5 h-3.5 group-hover:translate-x-1 transition" />
          </div>
        </router-link>

        <!-- Action 3: Backup Manager -->
        <router-link
          v-if="authStore.can('backup', 'read')"
          to="/backup"
          class="p-5 rounded-xl bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] hover:border-blue-400 dark:hover:border-[#4274D9]/60 hover:bg-slate-50 dark:hover:bg-[#121724] transition group flex flex-col justify-between"
        >
          <div class="space-y-3">
            <div
              class="w-10 h-10 rounded-xl bg-blue-50 dark:bg-[#141b2d] border border-blue-200 dark:border-[#293681] flex items-center justify-center text-blue-600 dark:text-[#D0E7E6] group-hover:text-blue-700 dark:group-hover:text-white transition"
            >
              <Database class="w-5 h-5" />
            </div>
            <div>
              <h3 class="text-sm font-bold text-slate-900 dark:text-white">Backup Manager</h3>
              <p class="text-xs text-slate-600 dark:text-slate-400 mt-1 leading-relaxed">
                Schedule automated PostgreSQL/MySQL dumps to NAS (SMB/SSH), S3, and Cloudflare R2.
              </p>
            </div>
          </div>
          <div
            class="pt-4 mt-2 border-t border-slate-200 dark:border-[#1b2234] flex items-center justify-between text-xs font-semibold text-blue-700 dark:text-[#95CCDD]"
          >
            <span>Open Backup Manager</span>
            <ArrowRight class="w-3.5 h-3.5 group-hover:translate-x-1 transition" />
          </div>
        </router-link>
      </div>
    </div>

    <!-- 3. TABLE RECENT BACKUPS MANAGER -->
    <div
      v-if="authStore.can('backup', 'read')"
      class="p-5 rounded-xl bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] space-y-4"
    >
      <div class="flex items-center justify-between border-b border-slate-200 dark:border-[#1b2234] pb-3">
        <div>
          <h2 class="text-xs font-bold text-blue-800 dark:text-[#95CCDD] uppercase tracking-wider">
            Recent Database Backups
          </h2>
          <p class="text-[11px] text-slate-500 dark:text-slate-400">
            Execution log of database dumps and cloud storage synchronization
          </p>
        </div>
        <div class="flex items-center gap-3">
          <button
            @click="fetchDashboardData"
            class="h-8 w-8 shrink-0 text-slate-400 hover:text-slate-700 dark:hover:text-white transition inline-flex items-center justify-center"
            title="Refresh Backup History"
          >
            <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          </button>
          <router-link to="/backup" class="text-xs text-blue-700 dark:text-[#95CCDD] font-semibold hover:underline">
            View All in Backup Manager &rarr;
          </router-link>
        </div>
      </div>

      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead>
            <tr
              class="border-b border-slate-200 dark:border-[#1b2234] text-slate-600 dark:text-[#95CCDD]/80 font-bold uppercase text-[10px] tracking-wider"
            >
              <th class="pb-2.5">Database</th>
              <th class="pb-2.5">Destination</th>
              <th class="pb-2.5">File Size</th>
              <th class="pb-2.5">Status</th>
              <th class="pb-2.5">Executed Time</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-200 dark:divide-[#1b2234]/60 text-slate-700 dark:text-slate-300">
            <tr v-for="h in backupHistory" :key="h.id" class="hover:bg-slate-50 dark:hover:bg-[#121724] transition">
              <td class="py-3 font-bold text-slate-900 dark:text-white">
                {{ h.dbName }} <span class="text-slate-500 font-normal">({{ h.dbType }})</span>
              </td>
              <td class="py-3 uppercase font-mono text-[10px] text-blue-700 dark:text-[#95CCDD] font-semibold">
                {{ h.destType }}
              </td>
              <td class="py-3 font-mono text-slate-500 dark:text-slate-400">
                {{ (h.fileSize / 1024 / 1024).toFixed(2) }} MB
              </td>
              <td class="py-3">
                <span
                  :class="[
                    h.status === 'success'
                      ? 'bg-emerald-50 dark:bg-emerald-500/10 text-emerald-700 dark:text-emerald-400 border-emerald-300 dark:border-emerald-500/20'
                      : 'bg-rose-50 dark:bg-rose-500/10 text-rose-700 dark:text-rose-400 border-rose-300 dark:border-rose-500/20',
                    'px-2 py-0.5 rounded text-[10px] font-bold uppercase border',
                  ]"
                >
                  {{ h.status }}
                </span>
              </td>
              <td class="py-3 text-slate-500 dark:text-slate-400 font-mono text-[11px]">
                {{ new Date(h.startedAt).toLocaleString() }}
              </td>
            </tr>
            <tr v-if="backupHistory.length === 0 && !loading">
              <td colspan="5" class="py-8 text-center text-slate-500 space-y-1">
                <Database class="w-6 h-6 text-slate-400 dark:text-slate-600 mx-auto mb-1" />
                <p>No database backup records found yet.</p>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import axios from '@/lib/api';
import { useAuthStore } from '../stores/auth';
import InfoButton from '../components/InfoButton.vue';
import {
  AlertCircle,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Plus,
  RefreshCw,
  Save,
  Trash2,
  Upload,
} from 'lucide-vue-next';
import type { components } from '../types/api';

interface Frontend {
  name: string;
  bind: string;
  mode: string;
  defaultBackend: string;
}
interface BackendServer {
  name: string;
  address: string;
  options: string;
}
interface Backend {
  name: string;
  mode: string;
  balance: string;
  servers: BackendServer[];
}
interface HAProxyConfig {
  hostId: string;
  mode: 'form' | 'raw';
  frontends: Frontend[];
  backends: Backend[];
  raw: string;
  updatedAt?: string;
}
// Shape of GET /ssh-connections, generated from docs/openapi.yaml.
type RemoteHost = components['schemas']['SSHConnection'];

const authStore = useAuthStore();
const canManage = computed(() => authStore.can('haproxy_config', 'manage'));

const hosts = ref<RemoteHost[]>([]);
const selectedHostId = ref('');
const config = ref<HAProxyConfig>({ hostId: '', mode: 'form', frontends: [], backends: [], raw: '' });
const status = ref<{ version: string; state: string } | null>(null);
const loading = ref(false);
const saving = ref(false);
const applying = ref(false);
const confirmApply = ref(false);
const notice = ref<{ type: 'success' | 'error'; message: string } | null>(null);
const output = ref('');
const canRead = computed(() => authStore.can('haproxy_config', 'read'));
const openBackends = ref<Record<number, boolean>>({});
const openFrontends = ref<Record<number, boolean>>({});
const toggleBackend = (i: number) => {
  openBackends.value = { ...openBackends.value, [i]: !openBackends.value[i] };
};
const toggleFrontend = (i: number) => {
  openFrontends.value = { ...openFrontends.value, [i]: !openFrontends.value[i] };
};

let noticeTimer: number | undefined;
const notify = (type: 'success' | 'error', message: string) => {
  notice.value = { type, message };
  window.clearTimeout(noticeTimer);
  noticeTimer = window.setTimeout(() => {
    notice.value = null;
  }, 3000);
};

type DeleteTarget =
  | { kind: 'frontend'; index: number; label: string }
  | { kind: 'backend'; index: number; label: string }
  | { kind: 'server'; backendIndex: number; index: number; label: string };
const deleteTarget = ref<DeleteTarget | null>(null);
const askDeleteFrontend = (index: number) => {
  deleteTarget.value = { kind: 'frontend', index, label: config.value.frontends[index]?.name || 'this frontend' };
};
const askDeleteBackend = (index: number) => {
  deleteTarget.value = { kind: 'backend', index, label: config.value.backends[index]?.name || 'this backend' };
};
const askDeleteServer = (backendIndex: number, index: number) => {
  const be = config.value.backends[backendIndex];
  deleteTarget.value = { kind: 'server', backendIndex, index, label: be?.servers[index]?.name || 'this server' };
};
const confirmDelete = () => {
  const t = deleteTarget.value;
  if (!t) return;
  if (t.kind === 'frontend') config.value.frontends.splice(t.index, 1);
  else if (t.kind === 'backend') config.value.backends.splice(t.index, 1);
  else config.value.backends[t.backendIndex]?.servers.splice(t.index, 1);
  deleteTarget.value = null;
};

const loadHosts = async () => {
  const res = await axios.get('/api/v1/ssh-connections');
  hosts.value = res.data.data || [];
  if (!selectedHostId.value && hosts.value.length) selectedHostId.value = hosts.value[0].id ?? '';
};

const loadConfig = async () => {
  if (!selectedHostId.value) return;
  loading.value = true;
  notice.value = null;
  output.value = '';
  try {
    const [cfgRes, statusRes] = await Promise.all([
      axios.get(`/api/v1/haproxy/${selectedHostId.value}/config`),
      axios.get(`/api/v1/haproxy/${selectedHostId.value}/status`).catch(() => null),
    ]);
    config.value = {
      ...cfgRes.data.data,
      frontends: cfgRes.data.data.frontends || [],
      backends: cfgRes.data.data.backends || [],
    };
    status.value = statusRes ? statusRes.data.data : null;
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to load HAProxy configuration.');
  } finally {
    loading.value = false;
  }
};

const syncFromRaw = async () => {
  if (!config.value.raw.trim()) {
    notify('error', 'Raw config is empty.');
    return;
  }
  await save();
  if (notice.value?.type === 'success') config.value.mode = 'form';
};

const save = async () => {
  saving.value = true;
  notice.value = null;
  try {
    const res = await axios.put(`/api/v1/haproxy/${selectedHostId.value}/config`, config.value);
    config.value = {
      ...res.data.data,
      frontends: res.data.data.frontends || [],
      backends: res.data.data.backends || [],
    };
    notify('success', 'Configuration saved. Apply to write it to the server.');
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to save configuration.');
  } finally {
    saving.value = false;
  }
};

const apply = async () => {
  if (!confirmApply.value) {
    confirmApply.value = true;
    return;
  }
  confirmApply.value = false;
  applying.value = true;
  notice.value = null;
  try {
    const saved = await axios.put(`/api/v1/haproxy/${selectedHostId.value}/config`, config.value);
    config.value = {
      ...saved.data.data,
      frontends: saved.data.data.frontends || [],
      backends: saved.data.data.backends || [],
    };
    const res = await axios.post(`/api/v1/haproxy/${selectedHostId.value}/apply`);
    output.value = res.data.output || '';
    notify('success', 'Configuration validated and applied.');
    await loadConfig();
  } catch (err: any) {
    output.value = err.response?.data?.output || '';
    notify('error', err.response?.data?.error || 'Apply failed.');
  } finally {
    applying.value = false;
  }
};

const addFrontend = () => {
  config.value.frontends.push({ name: '', bind: ':80', mode: 'http', defaultBackend: '' });
  openFrontends.value = { ...openFrontends.value, [config.value.frontends.length - 1]: true };
};
const addBackend = () => {
  config.value.backends.push({
    name: '',
    mode: 'http',
    balance: 'roundrobin',
    servers: [{ name: 's1', address: '', options: 'check' }],
  });
  openBackends.value = { ...openBackends.value, [config.value.backends.length - 1]: true };
};
const addServer = (be: Backend) =>
  be.servers.push({ name: `s${be.servers.length + 1}`, address: '', options: 'check' });

const hostName = computed(() => hosts.value.find((h) => h.id === selectedHostId.value)?.name || '');

onMounted(async () => {
  if (!canRead.value) return;
  await loadHosts();
  await loadConfig();
});
</script>

<template>
  <div class="space-y-6 max-w-7xl mx-auto font-sans">
    <div
      class="flex flex-col md:flex-row md:items-center justify-between gap-4 border-b border-slate-200 dark:border-[#1b2234] pb-4"
    >
      <div>
        <div class="flex items-center gap-2">
          <InfoButton
            title="HAProxy Configuration"
            description="Manage HAProxy frontends, backends, and raw config on an SSH host registered in Connections."
          />
          <h1 class="text-xl font-bold text-slate-900 dark:text-white tracking-tight">HAProxy Configuration</h1>
        </div>
        <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
          Manage frontends and backends, validate with <span class="font-mono">haproxy -c</span>, then reload the
          service.
        </p>
      </div>
      <div class="flex items-center gap-2">
        <select
          v-model="selectedHostId"
          @change="loadConfig"
          class="rounded-lg border border-slate-200 dark:border-[#1b2234] bg-white dark:bg-[#111624] px-3 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200"
          aria-label="Target SSH host from Connections"
        >
          <option v-for="h in hosts" :key="h.id" :value="h.id">{{ h.name }} ({{ h.host }})</option>
        </select>
        <button
          @click="loadConfig"
          :disabled="loading"
          class="p-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
          aria-label="Reload configuration"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
        </button>
      </div>
    </div>

    <div
      v-if="!canRead"
      class="rounded-xl border border-slate-200 dark:border-[#293247] p-6 text-sm text-slate-500 dark:text-slate-400"
    >
      You do not have access to HAProxy configuration.
    </div>

    <template v-else>
      <div
        v-if="notice"
        class="flex items-start gap-2 rounded-lg border p-3 text-xs"
        :class="
          notice.type === 'success'
            ? 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-900/40 dark:bg-emerald-900/20 dark:text-emerald-300'
            : 'border-rose-200 bg-rose-50 text-rose-700 dark:border-rose-900/40 dark:bg-rose-900/20 dark:text-rose-300'
        "
      >
        <CheckCircle2 v-if="notice.type === 'success'" class="w-4 h-4 shrink-0" />
        <AlertCircle v-else class="w-4 h-4 shrink-0" />
        <span class="whitespace-pre-wrap">{{ notice.message }}</span>
      </div>

      <div
        v-if="!hosts.length && !loading"
        class="rounded-xl border border-slate-200 dark:border-[#293247] p-6 space-y-3"
      >
        <p class="text-sm font-semibold text-slate-800 dark:text-slate-200">No SSH host in Connections</p>
        <p class="text-xs text-slate-500 dark:text-slate-400">
          HAProxy configures a host registered under the Connections menu. Add an SSH Host connection first.
        </p>
        <router-link
          to="/connections?add=ssh"
          class="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-blue-500"
          >Add SSH Host Connection</router-link
        >
      </div>

      <template v-else-if="selectedHostId">
        <div class="grid grid-cols-1 lg:grid-cols-4 gap-4">
          <div class="lg:col-span-3 space-y-4">
            <div class="rounded-xl border border-slate-200 dark:border-[#293247] bg-white dark:bg-[#111624]">
              <div class="flex flex-wrap items-center gap-2 border-b border-slate-200 dark:border-[#293247] px-3 py-2">
                <div
                  class="flex items-center gap-1 bg-slate-100 dark:bg-[#121826] p-0.5 rounded-lg border border-slate-200 dark:border-[#1b2234]"
                >
                  <button
                    @click="config.mode = 'form'"
                    class="px-3 py-1.5 rounded-md text-xs font-semibold transition"
                    :class="
                      config.mode === 'form'
                        ? 'bg-white dark:bg-[#1b2234] text-slate-900 dark:text-white shadow-xs'
                        : 'text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white'
                    "
                  >
                    Frontend / Backend
                  </button>
                  <button
                    @click="config.mode = 'raw'"
                    class="px-3 py-1.5 rounded-md text-xs font-semibold transition"
                    :class="
                      config.mode === 'raw'
                        ? 'bg-white dark:bg-[#1b2234] text-slate-900 dark:text-white shadow-xs'
                        : 'text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white'
                    "
                  >
                    Raw file
                  </button>
                </div>
                <div v-if="canManage" class="ml-auto flex items-center gap-2">
                  <button
                    @click="save"
                    :disabled="saving || applying"
                    class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 dark:border-slate-700 px-3 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
                  >
                    <Save class="w-3.5 h-3.5" /> {{ saving ? 'Saving…' : 'Save' }}
                  </button>
                  <button
                    @click="apply"
                    :disabled="saving || applying"
                    class="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-blue-500 disabled:opacity-40"
                  >
                    <Upload class="w-3.5 h-3.5" />
                    {{ applying ? 'Applying…' : confirmApply ? 'Confirm apply' : 'Save & apply' }}
                  </button>
                </div>
              </div>
              <p
                v-if="confirmApply"
                class="border-b border-amber-200 bg-amber-50 px-3 py-1.5 text-[11px] text-amber-700 dark:border-amber-900/40 dark:bg-amber-900/20 dark:text-amber-300"
              >
                Writes the saved config to the server and reloads HAProxy. Click Confirm apply to proceed.
              </p>

              <div v-if="config.mode === 'form'" class="p-4 space-y-6">
                <section>
                  <div class="flex items-center justify-between mb-2">
                    <h2 class="text-xs font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">
                      Backends ({{ config.backends.length }})
                    </h2>
                    <button
                      v-if="canManage"
                      @click="addBackend"
                      class="inline-flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800"
                    >
                      <Plus class="w-3.5 h-3.5" /> Backend
                    </button>
                  </div>
                  <div v-if="!config.backends.length" class="text-xs text-slate-500 dark:text-slate-400">
                    No backend yet.
                  </div>
                  <div
                    v-for="(be, bi) in config.backends"
                    :key="`be-${bi}`"
                    class="rounded-lg border border-slate-200 dark:border-[#293247] mb-2 overflow-hidden"
                  >
                    <div
                      class="flex items-center gap-2 px-3 py-2 bg-slate-50 dark:bg-[#141a28] cursor-pointer"
                      @click="toggleBackend(bi)"
                    >
                      <component
                        :is="openBackends[bi] ? ChevronDown : ChevronRight"
                        class="w-3.5 h-3.5 shrink-0 text-slate-400"
                      />
                      <span class="text-xs font-semibold text-slate-800 dark:text-slate-200 truncate">{{
                        be.name || 'Untitled backend'
                      }}</span>
                      <span class="hidden sm:inline text-[11px] text-slate-500 dark:text-slate-400 truncate"
                        >{{ be.mode || 'http' }} · {{ be.balance || 'round robin' }} ·
                        {{ be.servers.length }} server(s)</span
                      >
                      <button
                        v-if="canManage"
                        @click.stop="askDeleteBackend(bi)"
                        class="ml-auto shrink-0 p-1.5 rounded-md text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-900/20"
                        aria-label="Remove backend"
                      >
                        <Trash2 class="w-3.5 h-3.5" />
                      </button>
                    </div>
                    <div v-if="openBackends[bi]" class="p-3 space-y-3 border-t border-slate-200 dark:border-[#293247]">
                      <div class="grid grid-cols-1 md:grid-cols-3 gap-2">
                        <input
                          v-model="be.name"
                          placeholder="name"
                          class="rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-1.5 text-xs dark:text-slate-200"
                          :disabled="!canManage"
                        />
                        <select
                          v-model="be.mode"
                          class="rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-1.5 text-xs dark:text-slate-200"
                          :disabled="!canManage"
                        >
                          <option value="http">http</option>
                          <option value="tcp">tcp</option>
                        </select>
                        <input
                          v-model="be.balance"
                          placeholder="balance (roundrobin)"
                          class="rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-1.5 text-xs dark:text-slate-200"
                          :disabled="!canManage"
                        />
                      </div>
                      <div class="space-y-2">
                        <div
                          v-for="(srv, si) in be.servers"
                          :key="`srv-${si}`"
                          class="grid grid-cols-1 md:grid-cols-[1fr_1.4fr_1.4fr_auto] gap-2"
                        >
                          <input
                            v-model="srv.name"
                            placeholder="server name"
                            class="rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-1.5 text-xs dark:text-slate-200"
                            :disabled="!canManage"
                          />
                          <input
                            v-model="srv.address"
                            placeholder="10.0.0.10:8080"
                            class="rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-1.5 text-xs font-mono dark:text-slate-200"
                            :disabled="!canManage"
                          />
                          <input
                            v-model="srv.options"
                            placeholder="check"
                            class="rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-1.5 text-xs font-mono dark:text-slate-200"
                            :disabled="!canManage"
                          />
                          <button
                            v-if="canManage"
                            @click="askDeleteServer(bi, si)"
                            class="p-1.5 rounded-md text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-900/20"
                            aria-label="Remove server"
                          >
                            <Trash2 class="w-3.5 h-3.5" />
                          </button>
                        </div>
                        <button
                          v-if="canManage"
                          @click="addServer(be)"
                          class="inline-flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800"
                        >
                          <Plus class="w-3.5 h-3.5" /> Server
                        </button>
                      </div>
                    </div>
                  </div>
                </section>

                <section>
                  <div class="flex items-center justify-between mb-2">
                    <h2 class="text-xs font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">
                      Frontends ({{ config.frontends.length }})
                    </h2>
                    <button
                      v-if="canManage"
                      @click="addFrontend"
                      class="inline-flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800"
                    >
                      <Plus class="w-3.5 h-3.5" /> Frontend
                    </button>
                  </div>
                  <div v-if="!config.frontends.length" class="text-xs text-slate-500 dark:text-slate-400">
                    No frontend yet.
                  </div>
                  <div
                    v-for="(fe, fi) in config.frontends"
                    :key="`fe-${fi}`"
                    class="rounded-lg border border-slate-200 dark:border-[#293247] mb-2 overflow-hidden"
                  >
                    <div
                      class="flex items-center gap-2 px-3 py-2 bg-slate-50 dark:bg-[#141a28] cursor-pointer"
                      @click="toggleFrontend(fi)"
                    >
                      <component
                        :is="openFrontends[fi] ? ChevronDown : ChevronRight"
                        class="w-3.5 h-3.5 shrink-0 text-slate-400"
                      />
                      <span class="text-xs font-semibold text-slate-800 dark:text-slate-200 truncate">{{
                        fe.name || 'Untitled frontend'
                      }}</span>
                      <span
                        class="hidden sm:inline text-[11px] text-slate-500 dark:text-slate-400 font-mono truncate"
                        >{{ fe.bind || 'no bind' }}</span
                      >
                      <span class="hidden md:inline text-[11px] text-slate-500 dark:text-slate-400 truncate"
                        >→ {{ fe.defaultBackend || 'no backend' }}</span
                      >
                      <button
                        v-if="canManage"
                        @click.stop="askDeleteFrontend(fi)"
                        class="ml-auto shrink-0 p-1.5 rounded-md text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-900/20"
                        aria-label="Remove frontend"
                      >
                        <Trash2 class="w-3.5 h-3.5" />
                      </button>
                    </div>
                    <div
                      v-if="openFrontends[fi]"
                      class="p-3 border-t border-slate-200 dark:border-[#293247] grid grid-cols-1 md:grid-cols-4 gap-2"
                    >
                      <input
                        v-model="fe.name"
                        placeholder="name"
                        class="rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-1.5 text-xs dark:text-slate-200"
                        :disabled="!canManage"
                      />
                      <input
                        v-model="fe.bind"
                        placeholder=":80"
                        class="rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-1.5 text-xs font-mono dark:text-slate-200"
                        :disabled="!canManage"
                      />
                      <select
                        v-model="fe.mode"
                        class="rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-1.5 text-xs dark:text-slate-200"
                        :disabled="!canManage"
                      >
                        <option value="http">http</option>
                        <option value="tcp">tcp</option>
                      </select>
                      <select
                        v-model="fe.defaultBackend"
                        class="rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-1.5 text-xs dark:text-slate-200"
                        :disabled="!canManage"
                      >
                        <option value="">no default backend</option>
                        <option v-for="be in config.backends" :key="be.name" :value="be.name">{{ be.name }}</option>
                      </select>
                    </div>
                  </div>
                </section>
              </div>

              <div v-else class="p-4 space-y-2">
                <div class="flex items-start justify-between gap-2">
                  <p class="text-xs text-slate-500 dark:text-slate-400">
                    The whole file is written as-is. Validation and backup still run before install.
                  </p>
                  <button
                    v-if="canManage"
                    @click="syncFromRaw"
                    :disabled="saving || applying"
                    class="shrink-0 inline-flex items-center gap-1 text-xs px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
                  >
                    Sync from raw
                  </button>
                </div>
                <textarea
                  v-model="config.raw"
                  rows="22"
                  spellcheck="false"
                  class="w-full rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-[#0b0f18] p-3 font-mono text-xs text-slate-800 dark:text-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-400"
                  :readonly="!canManage"
                ></textarea>
              </div>
            </div>

            <pre
              v-if="output"
              class="rounded-lg border border-slate-200 dark:border-[#293247] bg-slate-50 dark:bg-[#0b0f18] p-3 text-[11px] font-mono text-slate-700 dark:text-slate-300 whitespace-pre-wrap"
              >{{ output }}</pre>
          </div>

          <aside class="space-y-3">
            <div
              class="rounded-xl border border-slate-200 dark:border-[#293247] bg-white dark:bg-[#111624] p-4 space-y-2"
            >
              <h2 class="text-xs font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">Service</h2>
              <p class="text-xs text-slate-700 dark:text-slate-300">
                Host: <span class="font-medium">{{ hostName }}</span>
              </p>
              <p class="text-xs text-slate-700 dark:text-slate-300">
                State: <span class="font-medium">{{ status?.state || 'unknown' }}</span>
              </p>
              <p v-if="status?.version" class="text-[11px] font-mono text-slate-500 dark:text-slate-400 break-all">
                {{ status.version }}
              </p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">
                File: <span class="font-mono">/etc/haproxy/haproxy.cfg</span>
              </p>
            </div>
            <div v-if="canManage" class="space-y-2">
              <button
                @click="apply"
                :disabled="saving || applying"
                class="w-full inline-flex items-center justify-center gap-2 rounded-lg bg-blue-600 text-white text-xs font-semibold px-3 py-2 hover:bg-blue-500 disabled:opacity-40"
              >
                <Upload class="w-4 h-4" />
                {{ applying ? 'Applying…' : confirmApply ? 'Confirm apply' : 'Save & apply' }}
              </button>
              <p v-if="confirmApply" class="text-[11px] text-amber-600 dark:text-amber-400">
                Writes the saved config to the server and reloads HAProxy. Click Confirm apply to proceed.
              </p>
            </div>
          </aside>
        </div>
      </template>
    </template>

    <div
      v-if="deleteTarget"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm"
      @click.self="deleteTarget = null"
    >
      <div
        class="w-full max-w-sm rounded-2xl bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] p-5 space-y-4 shadow-2xl text-center"
      >
        <div class="w-12 h-12 rounded-full bg-rose-500/10 text-rose-500 flex items-center justify-center mx-auto">
          <Trash2 class="w-6 h-6" />
        </div>
        <div class="space-y-1">
          <h3 class="text-sm font-bold text-slate-900 dark:text-white">Delete {{ deleteTarget.kind }}?</h3>
          <p class="text-xs text-slate-500 dark:text-slate-400">
            Are you sure you want to remove
            <strong class="text-slate-800 dark:text-slate-200">{{ deleteTarget.label }}</strong>? This is removed from
            the form; Save and apply to update the server.
          </p>
        </div>
        <div class="flex items-center justify-center gap-2 pt-2">
          <button
            @click="deleteTarget = null"
            class="px-3 py-1.5 text-xs font-semibold text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white"
          >
            Cancel
          </button>
          <button
            @click="confirmDelete"
            class="px-4 py-1.5 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-xs font-bold"
          >
            Confirm Delete
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

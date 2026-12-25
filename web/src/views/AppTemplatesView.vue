<script setup lang="ts">
import { computed, ref } from 'vue';
import axios from 'axios';
import { useAuthStore } from '../stores/auth';
import InfoButton from '../components/InfoButton.vue';
import { Boxes, RefreshCw, Rocket } from 'lucide-vue-next';

interface DockerConnection {
  id: string;
  name: string;
  driver: string;
  isDefault?: boolean;
}

interface Template {
  id: string;
  name: string;
  description: string;
  image: string;
  port: number;
  containerPort: number;
  env: { key: string; value: string }[];
  // Extra container started first (WordPress needs its database).
  database?: {
    name: string;
    image: string;
    env: { key: string; value: string }[];
  };
}

const randomPassword = () => {
  const bytes = new Uint8Array(12);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
};

const templates = ref<Template[]>([
  {
    id: 'wordpress',
    name: 'WordPress',
    description: 'Blog/CMS with its own MariaDB database container.',
    image: 'wordpress:latest',
    port: 8080,
    containerPort: 80,
    env: [
      { key: 'WORDPRESS_DB_HOST', value: 'hcp-wordpress-db:3306' },
      { key: 'WORDPRESS_DB_NAME', value: 'wordpress' },
      { key: 'WORDPRESS_DB_USER', value: 'wordpress' },
      { key: 'WORDPRESS_DB_PASSWORD', value: '' },
    ],
    database: {
      name: 'hcp-wordpress-db',
      image: 'mariadb:11',
      env: [
        { key: 'MARIADB_DATABASE', value: 'wordpress' },
        { key: 'MARIADB_USER', value: 'wordpress' },
        { key: 'MARIADB_PASSWORD', value: '' },
        { key: 'MARIADB_ROOT_PASSWORD', value: '' },
      ],
    },
  },
  {
    id: 'mariadb',
    name: 'MariaDB',
    description: 'MySQL-compatible database server.',
    image: 'mariadb:11',
    port: 3306,
    containerPort: 3306,
    env: [
      { key: 'MARIADB_ROOT_PASSWORD', value: '' },
    ],
  },
  {
    id: 'redis',
    name: 'Redis',
    description: 'In-memory cache and queue broker.',
    image: 'redis:7-alpine',
    port: 6379,
    containerPort: 6379,
    env: [],
  },
  {
    id: 'nginx',
    name: 'Nginx',
    description: 'Static web server / reverse proxy.',
    image: 'nginx:alpine',
    port: 8081,
    containerPort: 80,
    env: [],
  },
]);

const authStore = useAuthStore();
const connections = ref<DockerConnection[]>([]);
const selectedConnectionId = ref('');
const loadingConnections = ref(false);
const selectedTemplate = ref<Template | null>(null);
const form = ref({ name: '', port: 0, password: '' });
const deploying = ref(false);
const logs = ref<{ step: string; status: string; message: string; timestamp: string }[]>([]);
const failed = ref('');

const activeConnection = computed(() => connections.value.find((c) => c.id === selectedConnectionId.value) || null);

const fetchConnections = async () => {
  loadingConnections.value = true;
  try {
    const res = await axios.get('/api/v1/docker/connections');
    if (res.data?.success && Array.isArray(res.data.data)) {
      connections.value = res.data.data;
      if (!selectedConnectionId.value && connections.value.length > 0) {
        const def = connections.value.find((c) => c.isDefault);
        selectedConnectionId.value = def ? def.id : connections.value[0].id;
      }
    }
  } catch (err: any) {
    failed.value = err.response?.data?.error || 'Failed to load Docker connections';
  } finally {
    loadingConnections.value = false;
  }
};

const openTemplate = (t: Template) => {
  const pass = t.env.some((e) => e.key.includes('PASSWORD')) || t.database ? randomPassword() : '';
  selectedTemplate.value = t;
  form.value = { name: `hcp-${t.id}`, port: t.port, password: pass };
  logs.value = [];
  failed.value = '';
};

const closeTemplate = () => {
  if (deploying.value) return;
  selectedTemplate.value = null;
};

const pushLog = (step: string, status: string, message: string, timestamp?: string) => {
  logs.value.push({ step, status, message, timestamp: timestamp || new Date().toLocaleTimeString('en-US', { hour12: false }) });
};

const networkName = computed(() => selectedTemplate.value ? `hcp-${selectedTemplate.value.id}-net` : '');

const ensureNetwork = async () => {
  const res = await axios.get('/api/v1/docker/networks', { params: { connectionId: selectedConnectionId.value } });
  const list = res.data?.success && Array.isArray(res.data.data) ? res.data.data : [];
  if (list.some((n: any) => n.name === networkName.value)) return;
  await axios.post('/api/v1/docker/networks', { name: networkName.value, driver: 'bridge' }, { params: { connectionId: selectedConnectionId.value } });
};

const deployStream = async (payload: Record<string, unknown>) => {
  const token = authStore.token || '';
  const response = await fetch(
    `/api/v1/docker/containers/deploy-stream?connectionId=${encodeURIComponent(selectedConnectionId.value)}`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
      body: JSON.stringify(payload),
    }
  );
  if (!response.ok || !response.body) {
    let msg = `Server returned HTTP ${response.status}`;
    try {
      const j = await response.json();
      if (j.error) msg = j.error;
    } catch {}
    throw new Error(msg);
  }
  const reader = response.body.getReader();
  const decoder = new TextDecoder('utf-8');
  let buffer = '';
  let ok = false;
  const handleLine = (line: string) => {
    if (!line.startsWith('data: ')) return;
    try {
      const item = JSON.parse(line.slice(6).trim());
      pushLog(item.step || 'deploy', item.status || 'info', item.message || '', item.timestamp);
      if (item.status === 'error') failed.value = item.message || 'Deployment failed';
      if (item.step === 'complete' && item.status === 'success') ok = true;
    } catch {}
  };
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    const parts = buffer.split('\n\n');
    buffer = parts.pop() || '';
    for (const part of parts) part.split('\n').forEach(handleLine);
  }
  if (buffer.trim()) buffer.split('\n').forEach(handleLine);
  if (!ok) throw new Error(failed.value || 'Deployment ended without success result');
};

const deploy = async () => {
  const t = selectedTemplate.value;
  if (!t) return;
  if (!form.value.name.trim() || !form.value.port) {
    failed.value = 'Container name and host port are required';
    return;
  }
  deploying.value = true;
  failed.value = '';
  logs.value = [];
  const pass = form.value.password;

  const envFor = (env: { key: string; value: string }[]) =>
    env.map((e) => `${e.key}=${e.key.includes('PASSWORD') ? pass : e.value}`);

  try {
    await ensureNetwork();
    pushLog('network', 'success', `Network '${networkName.value}' ready on ${activeConnection.value?.name || 'Docker'}`);

    if (t.database) {
      pushLog('database', 'info', `Starting ${t.database.name} (${t.database.image})...`);
      await deployStream({
        name: t.database.name,
        image: t.database.image,
        portBindings: [],
        envVars: envFor(t.database.env),
        restartPolicy: 'unless-stopped',
        networkMode: networkName.value,
        visibility: 'public',
      });
    }

    await deployStream({
      name: form.value.name.trim(),
      image: t.image,
      portBindings: [`${form.value.port}:${t.containerPort}/tcp`],
      envVars: envFor(t.env),
      restartPolicy: 'unless-stopped',
      networkMode: networkName.value,
      visibility: 'public',
    });
  } catch (err: any) {
    failed.value = err.response?.data?.error || err.message || 'Deployment failed';
    pushLog('error', 'error', failed.value);
  } finally {
    deploying.value = false;
  }
};
</script>

<template>
  <div class="space-y-6 max-w-7xl mx-auto font-sans">
    <div class="flex flex-col md:flex-row md:items-center justify-between gap-4 border-b border-slate-200 dark:border-[#1b2234] pb-4">
      <div class="flex items-center gap-2">
        <h1 class="text-xl font-bold text-slate-900 dark:text-white tracking-tight">App Templates</h1>
        <InfoButton
          title="App Templates"
          description="Deploy ready-made applications into a Docker environment without filling every container field manually."
        />
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <select
          v-model="selectedConnectionId"
          class="px-3 py-1.5 text-xs rounded-lg bg-white dark:bg-[#121826] border border-slate-300 dark:border-[#1b2234] text-slate-700 dark:text-slate-300 focus:outline-none focus:border-blue-500"
        >
          <option v-for="c in connections" :key="c.id" :value="c.id">{{ c.name }} ({{ c.driver }})</option>
        </select>
        <button
          @click="fetchConnections"
          :disabled="loadingConnections"
          class="px-3 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-300 bg-white dark:bg-[#121826] border border-slate-300 dark:border-[#1b2234] hover:bg-slate-50 dark:hover:bg-[#1a2336] rounded-lg transition flex items-center gap-1.5 cursor-pointer disabled:opacity-50"
        >
          <RefreshCw class="w-3.5 h-3.5 text-slate-500 dark:text-slate-400" :class="loadingConnections ? 'animate-spin' : ''" />
          <span>Refresh</span>
        </button>
      </div>
    </div>

    <div v-if="failed && !selectedTemplate" class="p-3 rounded-lg text-xs border bg-rose-500/10 border-rose-500/30 text-rose-700 dark:text-rose-400">
      {{ failed }}
    </div>

    <div v-if="!selectedTemplate" class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 gap-4">
      <article
        v-for="t in templates"
        :key="t.id"
        class="flex flex-col rounded-xl border border-slate-200 dark:border-[#293247] bg-white dark:bg-[#111624] shadow-sm transition hover:border-slate-400 dark:hover:border-slate-500 hover:shadow-md"
      >
        <div class="flex-1 p-4 sm:p-5 space-y-2">
          <div class="flex items-center justify-between gap-2">
            <h2 class="text-sm font-bold text-slate-900 dark:text-white">{{ t.name }}</h2>
            <span class="text-[10px] font-mono text-slate-500 dark:text-slate-400">{{ t.image }}</span>
          </div>
          <p class="text-xs text-slate-600 dark:text-slate-300">{{ t.description }}</p>
          <p v-if="t.database" class="text-[11px] text-slate-500 dark:text-slate-400">
            Also starts {{ t.database.image }} with generated password.
          </p>
        </div>
        <div class="px-4 pb-4 sm:px-5 sm:pb-5">
          <button
            @click="openTemplate(t)"
            :disabled="!selectedConnectionId"
            class="w-full py-2 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-xs font-bold transition flex items-center justify-center gap-1.5 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
          >
            <Rocket class="w-3.5 h-3.5" />
            <span>Deploy {{ t.name }}</span>
          </button>
        </div>
      </article>

      <div v-if="!loadingConnections && connections.length === 0" class="sm:col-span-2 xl:col-span-3 p-4 rounded-xl border border-slate-200 dark:border-[#293247] bg-white dark:bg-[#111624] text-xs text-slate-600 dark:text-slate-300 flex items-center gap-2">
        <Boxes class="w-4 h-4 text-slate-400" />
        <span>No Docker connection registered. Add one in Management Containers first.</span>
      </div>
    </div>

    <div v-else class="max-w-3xl mx-auto bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] rounded-xl p-5 sm:p-6 space-y-4 shadow-xs">
      <div class="flex items-start justify-between gap-3 border-b border-slate-200 dark:border-[#1b2234] pb-3">
        <div>
          <h2 class="text-sm font-bold text-slate-900 dark:text-white">Deploy {{ selectedTemplate.name }}</h2>
          <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
            Target: {{ activeConnection?.name || 'Docker connection' }} · network {{ networkName }}
          </p>
        </div>
        <button @click="closeTemplate" :disabled="deploying" class="text-xs text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white cursor-pointer disabled:opacity-50">
          Cancel
        </button>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
        <div>
          <label class="block font-semibold text-slate-700 dark:text-slate-300 mb-1">Container Name</label>
          <input
            v-model="form.name"
            :disabled="deploying"
            class="w-full px-3 py-2 rounded-lg bg-slate-50 dark:bg-[#141824] border border-slate-200 dark:border-[#1f283d] text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
          />
        </div>
        <div>
          <label class="block font-semibold text-slate-700 dark:text-slate-300 mb-1">Host Port</label>
          <input
            v-model.number="form.port"
            type="number"
            :disabled="deploying"
            class="w-full px-3 py-2 rounded-lg bg-slate-50 dark:bg-[#141824] border border-slate-200 dark:border-[#1f283d] text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
          />
        </div>
        <div v-if="selectedTemplate.env.some((e) => e.key.includes('PASSWORD')) || selectedTemplate.database" class="sm:col-span-2">
          <label class="block font-semibold text-slate-700 dark:text-slate-300 mb-1">Generated Password (database)</label>
          <input
            v-model="form.password"
            :disabled="deploying"
            class="w-full px-3 py-2 rounded-lg bg-slate-50 dark:bg-[#141824] border border-slate-200 dark:border-[#1f283d] text-slate-900 dark:text-white font-mono focus:outline-none focus:border-blue-500"
          />
          <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-1">Save this password before deploying.</p>
        </div>
      </div>

      <div class="flex justify-end gap-2 pt-2 border-t border-slate-200 dark:border-[#1b2234]">
        <button
          @click="deploy"
          :disabled="deploying || !selectedConnectionId"
          class="px-4 py-2 bg-blue-600 hover:bg-blue-500 text-white rounded-lg text-xs font-bold transition flex items-center gap-2 cursor-pointer disabled:opacity-50"
        >
          <RefreshCw v-if="deploying" class="w-3.5 h-3.5 animate-spin" />
          <span>{{ deploying ? 'Deploying...' : 'Deploy' }}</span>
        </button>
      </div>

      <div v-if="logs.length" class="space-y-2">
        <div class="flex items-center justify-between">
          <h3 class="text-xs font-bold text-slate-900 dark:text-white uppercase tracking-wider">Deployment Log</h3>
          <span
            class="text-[10px] font-bold uppercase px-2 py-0.5 rounded-full"
            :class="failed ? 'bg-rose-500/10 text-rose-600 dark:text-rose-400' : deploying ? 'bg-amber-500/10 text-amber-600 dark:text-amber-400' : 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'"
          >
            {{ failed ? 'Failed' : deploying ? 'In progress' : 'Success' }}
          </span>
        </div>
        <div class="max-h-64 overflow-y-auto rounded-lg border border-slate-200 dark:border-[#1b2234] bg-slate-950 text-[11px] font-mono p-3 space-y-1">
          <div v-for="(log, idx) in logs" :key="idx" class="flex gap-2 items-start">
            <span class="text-slate-500 shrink-0">{{ log.timestamp }}</span>
            <span class="shrink-0 uppercase" :class="log.status === 'error' ? 'text-rose-400' : log.status === 'success' ? 'text-emerald-400' : 'text-sky-400'">{{ log.step }}</span>
            <span class="break-all" :class="log.status === 'error' ? 'text-rose-300' : 'text-slate-300'">{{ log.message }}</span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import axios from 'axios';
import { useAuthStore } from '../stores/auth';
import InfoButton from '../components/InfoButton.vue';
import { Activity, AlertCircle, CheckCircle2, Loader2, RefreshCw, Save, ScrollText, Send } from 'lucide-vue-next';

interface ExportSettings {
  tracesEnabled: boolean;
  logsEnabled: boolean;
  endpoint: string;
  protocol: 'grpc' | 'http';
  insecure: boolean;
  headers: Record<string, string>;
  serviceName: string;
  updatedAt?: string;
}

const authStore = useAuthStore();
const canManage = computed(() => authStore.can('opentelemetry_config', 'manage'));

const form = ref<ExportSettings>({
  tracesEnabled: false,
  logsEnabled: false,
  endpoint: '',
  protocol: 'grpc',
  insecure: true,
  headers: {},
  serviceName: 'hephaestus-control-panel',
});
const headersText = ref('');
const loading = ref(false);
const saving = ref(false);
const testing = ref(false);
const notice = ref<{ type: 'success' | 'error'; message: string } | null>(null);
let noticeTimer: ReturnType<typeof setTimeout> | undefined;

const notify = (type: 'success' | 'error', message: string) => {
  notice.value = { type, message };
  if (noticeTimer) clearTimeout(noticeTimer);
  noticeTimer = setTimeout(() => { notice.value = null; }, 3000);
};

const headersToText = (headers: Record<string, string>) =>
  Object.entries(headers || {}).map(([k, v]) => `${k}: ${v}`).join('\n');

const textToHeaders = (text: string): Record<string, string> => {
  const out: Record<string, string> = {};
  for (const raw of text.split('\n')) {
    const line = raw.trim();
    if (!line || line.startsWith('#')) continue;
    const idx = line.indexOf(':') >= 0 ? line.indexOf(':') : line.indexOf('=');
    if (idx <= 0) continue;
    const key = line.slice(0, idx).trim();
    const value = line.slice(idx + 1).trim();
    if (key) out[key] = value;
  }
  return out;
};

const applySettings = (data: ExportSettings) => {
  form.value = {
    tracesEnabled: !!data.tracesEnabled,
    logsEnabled: !!data.logsEnabled,
    endpoint: data.endpoint || '',
    protocol: data.protocol === 'http' ? 'http' : 'grpc',
    insecure: data.insecure !== false,
    headers: data.headers || {},
    serviceName: data.serviceName || 'hephaestus-control-panel',
    updatedAt: data.updatedAt,
  };
  headersText.value = headersToText(form.value.headers);
};

const fetchSettings = async () => {
  loading.value = true;
  try {
    const res = await axios.get('/api/v1/otel/export');
    if (res.data?.success && res.data.data) applySettings(res.data.data);
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to load telemetry export settings.');
  } finally {
    loading.value = false;
  }
};

const payload = (): ExportSettings => ({
  ...form.value,
  headers: textToHeaders(headersText.value),
});

const save = async () => {
  if (!canManage.value) return;
  saving.value = true;
  try {
    const res = await axios.put('/api/v1/otel/export', payload());
    if (res.data?.data) applySettings(res.data.data);
    notify('success', res.data?.message || 'Telemetry export settings saved.');
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to save settings.');
  } finally {
    saving.value = false;
  }
};

const test = async () => {
  testing.value = true;
  try {
    const res = await axios.post('/api/v1/otel/export/test', payload());
    notify('success', res.data?.message || 'Test telemetry exported successfully.');
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Test export failed.');
  } finally {
    testing.value = false;
  }
};

onMounted(fetchSettings);
</script>

<template>
  <div class="space-y-6 max-w-7xl mx-auto font-sans">
    <div class="flex flex-col md:flex-row md:items-center justify-between gap-4 border-b border-slate-200 dark:border-[#1b2234] pb-4">
      <div class="flex items-center gap-2">
        <div>
          <h1 class="text-xl font-bold text-slate-900 dark:text-white tracking-tight">Telemetry Export</h1>
          <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
            Send HCP traces and logs via OpenTelemetry (OTLP) to Data Prepper, an APM, or any compatible backend.
          </p>
        </div>
        <InfoButton
          title="Telemetry Export"
          description="Enable OpenTelemetry traces and logs for Hephaestus itself and export them over OTLP (gRPC or HTTP) to Data Prepper or an OpenTelemetry-compatible APM."
        />
      </div>
      <button
        @click="fetchSettings"
        :disabled="loading"
        class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-slate-100 hover:bg-slate-200 dark:bg-[#1a2233] dark:hover:bg-[#222d42] text-slate-700 dark:text-slate-200 text-xs font-semibold border border-slate-200 dark:border-[#1b2234] transition cursor-pointer disabled:opacity-50"
      >
        <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
        <span>Refresh</span>
      </button>
    </div>

    <div
      v-if="notice"
      :class="[
        'p-3 rounded-xl text-xs font-medium flex items-center gap-2',
        notice.type === 'success'
          ? 'bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800/50 text-emerald-800 dark:text-emerald-300'
          : 'bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800/50 text-rose-800 dark:text-rose-300'
      ]"
    >
      <CheckCircle2 v-if="notice.type === 'success'" class="w-4 h-4 shrink-0" />
      <AlertCircle v-else class="w-4 h-4 shrink-0" />
      <span>{{ notice.message }}</span>
    </div>

    <div class="space-y-4">
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <button
          type="button"
          @click="form.tracesEnabled = !form.tracesEnabled"
          :disabled="!canManage"
          :class="[
            'flex items-center gap-3 p-4 rounded-xl border text-left transition cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed',
            form.tracesEnabled
              ? 'bg-emerald-50 dark:bg-emerald-500/10 border-emerald-300 dark:border-emerald-500/40'
              : 'bg-white dark:bg-[#0e121c] border-slate-200 dark:border-[#1b2234]'
          ]"
        >
          <div class="w-9 h-9 rounded-lg bg-slate-100 dark:bg-[#1a2233] text-slate-500 dark:text-slate-300 flex items-center justify-center">
            <Activity class="w-4 h-4" />
          </div>
          <div class="flex-1 min-w-0">
            <p class="text-sm font-bold text-slate-900 dark:text-white">Traces</p>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">Export request spans over OTLP.</p>
          </div>
          <span
            :class="['w-10 h-5 rounded-full relative transition shrink-0', form.tracesEnabled ? 'bg-emerald-500' : 'bg-slate-300 dark:bg-slate-600']"
          >
            <span :class="['absolute top-0.5 w-4 h-4 rounded-full bg-white transition-all', form.tracesEnabled ? 'left-5' : 'left-0.5']"></span>
          </span>
        </button>

        <button
          type="button"
          @click="form.logsEnabled = !form.logsEnabled"
          :disabled="!canManage"
          :class="[
            'flex items-center gap-3 p-4 rounded-xl border text-left transition cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed',
            form.logsEnabled
              ? 'bg-emerald-50 dark:bg-emerald-500/10 border-emerald-300 dark:border-emerald-500/40'
              : 'bg-white dark:bg-[#0e121c] border-slate-200 dark:border-[#1b2234]'
          ]"
        >
          <div class="w-9 h-9 rounded-lg bg-slate-100 dark:bg-[#1a2233] text-slate-500 dark:text-slate-300 flex items-center justify-center">
            <ScrollText class="w-4 h-4" />
          </div>
          <div class="flex-1 min-w-0">
            <p class="text-sm font-bold text-slate-900 dark:text-white">Logs</p>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">Export application logs over OTLP.</p>
          </div>
          <span
            :class="['w-10 h-5 rounded-full relative transition shrink-0', form.logsEnabled ? 'bg-emerald-500' : 'bg-slate-300 dark:bg-slate-600']"
          >
            <span :class="['absolute top-0.5 w-4 h-4 rounded-full bg-white transition-all', form.logsEnabled ? 'left-5' : 'left-0.5']"></span>
          </span>
        </button>
      </div>

      <div class="p-5 bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] rounded-xl shadow-sm space-y-4">
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <div class="sm:col-span-2">
            <label class="text-xs font-bold text-slate-700 dark:text-slate-300">OTLP Endpoint</label>
            <input
              v-model="form.endpoint"
              :disabled="!canManage"
              placeholder="e.g. 10.20.3.36:4317 or https://apm.example.com:4318"
              class="mt-1 w-full bg-slate-50 dark:bg-[#121826] border border-slate-200 dark:border-[#1b2234] rounded-lg px-3 py-1.5 text-xs text-slate-900 dark:text-white placeholder-slate-400 focus:outline-none focus:border-blue-500 disabled:opacity-60"
            />
            <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-1">
              gRPC typically uses :4317, HTTP/protobuf uses :4318 or your APM's OTLP URL.
            </p>
          </div>
          <div>
            <label class="text-xs font-bold text-slate-700 dark:text-slate-300">Protocol</label>
            <select
              v-model="form.protocol"
              :disabled="!canManage"
              class="mt-1 w-full bg-slate-50 dark:bg-[#121826] border border-slate-200 dark:border-[#1b2234] rounded-lg px-3 py-1.5 text-xs text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 disabled:opacity-60"
            >
              <option value="grpc">gRPC (OTLP)</option>
              <option value="http">HTTP / protobuf (OTLP)</option>
            </select>
          </div>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label class="text-xs font-bold text-slate-700 dark:text-slate-300">Service Name</label>
            <input
              v-model="form.serviceName"
              :disabled="!canManage"
              placeholder="hephaestus-control-panel"
              class="mt-1 w-full bg-slate-50 dark:bg-[#121826] border border-slate-200 dark:border-[#1b2234] rounded-lg px-3 py-1.5 text-xs text-slate-900 dark:text-white placeholder-slate-400 focus:outline-none focus:border-blue-500 disabled:opacity-60"
            />
          </div>
          <div class="flex items-end">
            <button
              type="button"
              @click="form.insecure = !form.insecure"
              :disabled="!canManage"
              class="flex items-center gap-2 px-3 py-1.5 rounded-lg border border-slate-200 dark:border-[#1b2234] bg-slate-50 dark:bg-[#121826] text-xs text-slate-700 dark:text-slate-200 disabled:opacity-60"
            >
              <span :class="['w-8 h-4 rounded-full relative transition', form.insecure ? 'bg-amber-500' : 'bg-emerald-500']">
                <span :class="['absolute top-0.5 w-3 h-3 rounded-full bg-white transition-all', form.insecure ? 'left-0.5' : 'left-4']"></span>
              </span>
              <span>{{ form.insecure ? 'Plaintext (no TLS)' : 'TLS enabled' }}</span>
            </button>
          </div>
        </div>

        <div>
          <label class="text-xs font-bold text-slate-700 dark:text-slate-300">Headers / Auth</label>
          <textarea
            v-model="headersText"
            :disabled="!canManage"
            rows="3"
            placeholder="authorization: Bearer <token>&#10;x-api-key: <key>"
            class="mt-1 w-full bg-slate-50 dark:bg-[#121826] border border-slate-200 dark:border-[#1b2234] rounded-lg px-3 py-2 text-xs font-mono text-slate-900 dark:text-white placeholder-slate-400 focus:outline-none focus:border-blue-500 disabled:opacity-60 resize-y"
          ></textarea>
          <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-1">One <code class="font-mono">Key: Value</code> per line. Used for APM authentication.</p>
        </div>

        <div class="flex flex-wrap items-center gap-2 pt-1">
          <button
            @click="save"
            :disabled="!canManage || saving"
            class="flex items-center gap-1.5 px-4 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-xs font-bold transition cursor-pointer disabled:opacity-50"
          >
            <Loader2 v-if="saving" class="w-3.5 h-3.5 animate-spin" />
            <Save v-else class="w-3.5 h-3.5" />
            <span>{{ saving ? 'Saving...' : 'Save & Apply' }}</span>
          </button>
          <button
            @click="test"
            :disabled="testing || !form.endpoint"
            class="flex items-center gap-1.5 px-4 py-1.5 rounded-lg bg-slate-100 hover:bg-slate-200 dark:bg-[#1a2233] dark:hover:bg-[#222d42] text-slate-700 dark:text-slate-200 text-xs font-semibold border border-slate-200 dark:border-[#1b2234] transition cursor-pointer disabled:opacity-50"
          >
            <Loader2 v-if="testing" class="w-3.5 h-3.5 animate-spin" />
            <Send v-else class="w-3.5 h-3.5" />
            <span>{{ testing ? 'Testing...' : 'Test Export' }}</span>
          </button>
          <span v-if="form.updatedAt" class="text-[11px] text-slate-400 dark:text-slate-500 ml-auto">
            Last applied: {{ new Date(form.updatedAt).toLocaleString() }}
          </span>
        </div>
      </div>
    </div>
  </div>
</template>

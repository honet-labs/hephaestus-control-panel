<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import axios from '@/lib/api';
import { useAuthStore } from '../stores/auth';
import { AlertCircle, CheckCircle2, Loader2, RefreshCw, Save, Send } from 'lucide-vue-next';

interface SignalSettings {
  enabled: boolean;
  endpoint: string;
  protocol: 'grpc' | 'http';
  insecure: boolean;
  headers: Record<string, string>;
}

interface ExportSettings {
  traces: SignalSettings;
  logs: SignalSettings;
  serviceName: string;
  updatedAt?: string;
}

const authStore = useAuthStore();
const canManage = computed(() => authStore.can('opentelemetry_config', 'manage'));

const emptySignal = (): SignalSettings => ({
  enabled: false,
  endpoint: '',
  protocol: 'grpc',
  insecure: true,
  headers: {},
});
const form = ref<ExportSettings>({
  traces: emptySignal(),
  logs: emptySignal(),
  serviceName: 'hephaestus-control-panel',
});
const tracesHeaders = ref('');
const logsHeaders = ref('');
const loading = ref(false);
const saving = ref(false);
const testingTarget = ref<'' | 'traces' | 'logs'>('');
const notice = ref<{ type: 'success' | 'error'; message: string } | null>(null);
let noticeTimer: ReturnType<typeof setTimeout> | undefined;

const notify = (type: 'success' | 'error', message: string) => {
  notice.value = { type, message };
  if (noticeTimer) clearTimeout(noticeTimer);
  noticeTimer = setTimeout(() => {
    notice.value = null;
  }, 3000);
};

const headersToText = (headers: Record<string, string>) =>
  Object.entries(headers || {})
    .map(([k, v]) => `${k}: ${v}`)
    .join('\n');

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
    traces: { ...emptySignal(), ...(data.traces || {}) },
    logs: { ...emptySignal(), ...(data.logs || {}) },
    serviceName: data.serviceName || 'hephaestus-control-panel',
    updatedAt: data.updatedAt,
  };
  tracesHeaders.value = headersToText(form.value.traces.headers);
  logsHeaders.value = headersToText(form.value.logs.headers);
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
  serviceName: form.value.serviceName,
  traces: { ...form.value.traces, headers: textToHeaders(tracesHeaders.value) },
  logs: { ...form.value.logs, headers: textToHeaders(logsHeaders.value) },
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

const test = async (target: 'traces' | 'logs') => {
  testingTarget.value = target;
  try {
    const res = await axios.post('/api/v1/otel/export/test', { ...payload(), target });
    notify('success', res.data?.message || `${target} export test succeeded.`);
  } catch (err: any) {
    notify('error', err.response?.data?.error || `${target} export test failed.`);
  } finally {
    testingTarget.value = '';
  }
};

onMounted(fetchSettings);
</script>

<template>
  <div class="space-y-4">
    <div
      v-if="notice"
      :class="[
        'p-3 rounded-xl text-xs font-medium flex items-center gap-2',
        notice.type === 'success'
          ? 'bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800/50 text-emerald-800 dark:text-emerald-300'
          : 'bg-rose-50 dark:bg-rose-950/40 border border-rose-200 dark:border-rose-800/50 text-rose-800 dark:text-rose-300',
      ]"
    >
      <CheckCircle2 v-if="notice.type === 'success'" class="w-4 h-4 shrink-0" />
      <AlertCircle v-else class="w-4 h-4 shrink-0" />
      <span>{{ notice.message }}</span>
    </div>

    <div class="flex flex-wrap items-center gap-3">
      <div class="flex-1 min-w-[200px]">
        <label class="text-xs font-bold text-slate-700 dark:text-slate-300">Service Name</label>
        <input
          v-model="form.serviceName"
          :disabled="!canManage"
          placeholder="hephaestus-control-panel"
          class="mt-1 w-full bg-slate-50 dark:bg-[#121826] border border-slate-200 dark:border-[#1b2234] rounded-lg px-3 py-1.5 text-xs text-slate-900 dark:text-white placeholder-slate-400 focus:outline-none focus:border-blue-500 disabled:opacity-60"
        />
      </div>
      <button
        @click="fetchSettings"
        :disabled="loading"
        class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-slate-100 hover:bg-slate-200 dark:bg-[#1a2233] dark:hover:bg-[#222d42] text-slate-700 dark:text-slate-200 text-xs font-semibold border border-slate-200 dark:border-[#1b2234] transition cursor-pointer disabled:opacity-50 self-end"
      >
        <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
        <span>Refresh</span>
      </button>
      <button
        @click="save"
        :disabled="!canManage || saving"
        class="flex items-center gap-1.5 px-4 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-xs font-bold transition cursor-pointer disabled:opacity-50 self-end"
      >
        <Loader2 v-if="saving" class="w-3.5 h-3.5 animate-spin" />
        <Save v-else class="w-3.5 h-3.5" />
        <span>{{ saving ? 'Saving...' : 'Save & Apply' }}</span>
      </button>
    </div>

    <div class="grid grid-cols-1 xl:grid-cols-2 gap-4">
      <section
        v-for="signal in ['traces', 'logs'] as const"
        :key="signal"
        class="p-5 bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] rounded-xl shadow-sm space-y-4"
      >
        <div class="flex items-center justify-between gap-3">
          <div>
            <h2 class="text-sm font-bold text-slate-900 dark:text-white capitalize">{{ signal }}</h2>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">
              {{ signal === 'traces' ? 'Request spans exported over OTLP.' : 'Application logs exported over OTLP.' }}
            </p>
          </div>
          <button
            type="button"
            @click="form[signal].enabled = !form[signal].enabled"
            :disabled="!canManage"
            :class="[
              'w-10 h-5 rounded-full relative transition shrink-0 cursor-pointer disabled:opacity-60',
              form[signal].enabled ? 'bg-emerald-500' : 'bg-slate-300 dark:bg-slate-600',
            ]"
            :aria-label="`Toggle ${signal} export`"
          >
            <span
              :class="[
                'absolute top-0.5 w-4 h-4 rounded-full bg-white transition-all',
                form[signal].enabled ? 'left-5' : 'left-0.5',
              ]"
            ></span>
          </button>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <div class="sm:col-span-2">
            <label class="text-[11px] font-bold text-slate-700 dark:text-slate-300">OTLP Endpoint</label>
            <input
              v-model="form[signal].endpoint"
              :disabled="!canManage"
              placeholder="10.20.3.36:4317"
              class="mt-1 w-full bg-slate-50 dark:bg-[#121826] border border-slate-200 dark:border-[#1b2234] rounded-lg px-3 py-1.5 text-xs text-slate-900 dark:text-white placeholder-slate-400 focus:outline-none focus:border-blue-500 disabled:opacity-60"
            />
          </div>
          <div>
            <label class="text-[11px] font-bold text-slate-700 dark:text-slate-300">Protocol</label>
            <select
              v-model="form[signal].protocol"
              :disabled="!canManage"
              class="mt-1 w-full bg-slate-50 dark:bg-[#121826] border border-slate-200 dark:border-[#1b2234] rounded-lg px-3 py-1.5 text-xs text-slate-900 dark:text-white focus:outline-none focus:border-blue-500 disabled:opacity-60"
            >
              <option value="grpc">gRPC (OTLP)</option>
              <option value="http">HTTP / protobuf (OTLP)</option>
            </select>
          </div>
        </div>

        <div class="flex items-center gap-2">
          <button
            type="button"
            @click="form[signal].insecure = !form[signal].insecure"
            :disabled="!canManage"
            class="flex items-center gap-2 px-3 py-1.5 rounded-lg border border-slate-200 dark:border-[#1b2234] bg-slate-50 dark:bg-[#121826] text-xs text-slate-700 dark:text-slate-200 disabled:opacity-60"
          >
            <span
              :class="[
                'w-8 h-4 rounded-full relative transition',
                form[signal].insecure ? 'bg-amber-500' : 'bg-emerald-500',
              ]"
            >
              <span
                :class="[
                  'absolute top-0.5 w-3 h-3 rounded-full bg-white transition-all',
                  form[signal].insecure ? 'left-0.5' : 'left-4',
                ]"
              ></span>
            </span>
            <span>{{ form[signal].insecure ? 'Plaintext (no TLS)' : 'TLS enabled' }}</span>
          </button>
        </div>

        <div>
          <label class="text-[11px] font-bold text-slate-700 dark:text-slate-300">Headers / Auth</label>
          <textarea
            v-if="signal === 'traces'"
            v-model="tracesHeaders"
            :disabled="!canManage"
            rows="2"
            placeholder="authorization: Bearer <token>"
            class="mt-1 w-full bg-slate-50 dark:bg-[#121826] border border-slate-200 dark:border-[#1b2234] rounded-lg px-3 py-2 text-xs font-mono text-slate-900 dark:text-white placeholder-slate-400 focus:outline-none focus:border-blue-500 disabled:opacity-60 resize-y"
          ></textarea>
          <textarea
            v-else
            v-model="logsHeaders"
            :disabled="!canManage"
            rows="2"
            placeholder="authorization: Bearer <token>"
            class="mt-1 w-full bg-slate-50 dark:bg-[#121826] border border-slate-200 dark:border-[#1b2234] rounded-lg px-3 py-2 text-xs font-mono text-slate-900 dark:text-white placeholder-slate-400 focus:outline-none focus:border-blue-500 disabled:opacity-60 resize-y"
          ></textarea>
          <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-1">
            One <code class="font-mono">Key: Value</code> per line.
          </p>
        </div>

        <button
          @click="test(signal)"
          :disabled="testingTarget !== '' || !form[signal].endpoint"
          class="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-slate-100 hover:bg-slate-200 dark:bg-[#1a2233] dark:hover:bg-[#222d42] text-slate-700 dark:text-slate-200 text-xs font-semibold border border-slate-200 dark:border-[#1b2234] transition cursor-pointer disabled:opacity-50"
        >
          <Loader2 v-if="testingTarget === signal" class="w-3.5 h-3.5 animate-spin" />
          <Send v-else class="w-3.5 h-3.5" />
          <span>{{ testingTarget === signal ? 'Testing...' : `Test ${signal}` }}</span>
        </button>
      </section>
    </div>

    <p v-if="form.updatedAt" class="text-[11px] text-slate-400 dark:text-slate-500">
      Last applied: {{ new Date(form.updatedAt).toLocaleString() }}
    </p>
  </div>
</template>

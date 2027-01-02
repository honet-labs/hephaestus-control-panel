<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue';
import axios from '@/lib/api';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import '@xterm/xterm/css/xterm.css';
import { Upload, X, SquareTerminal, RefreshCw } from 'lucide-vue-next';
import { useAuthStore } from '../stores/auth';
import { handleTerminalClipboardShortcut } from '../lib/terminalClipboard';

const props = defineProps<{
  isOpen: boolean;
  connectionId: string;
  containerId: string;
  containerName: string;
}>();

const emit = defineEmits<{
  (e: 'close'): void;
}>();

const authStore = useAuthStore();
const terminalHost = ref<HTMLElement | null>(null);
const fileInput = ref<HTMLInputElement | null>(null);
const connected = ref(false);
const connecting = ref(false);
const uploading = ref(false);
const statusMessage = ref('');
const statusError = ref('');

let term: Terminal | null = null;
let fitAddon: FitAddon | null = null;
let ws: WebSocket | null = null;

const resetTerminal = () => {
  if (term) {
    term.dispose();
    term = null;
  }
  fitAddon = null;
  terminalHost.value = null;
};

const closeSocket = () => {
  if (ws) {
    ws.onclose = null;
    ws.onerror = null;
    ws.onmessage = null;
    try {
      ws.close();
    } catch {}
    ws = null;
  }
  connected.value = false;
};

const sendResize = () => {
  if (!term || !ws || ws.readyState !== WebSocket.OPEN) return;
  try {
    ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }));
  } catch {}
};

const connect = () => {
  if (!props.connectionId || !props.containerId || connecting.value) return;
  closeSocket();
  connected.value = false;
  connecting.value = true;
  statusError.value = '';
  // Every reconnect starts a new shell, so drop the old buffer instead of
  // stacking another prompt on top of the previous session's output.
  term?.reset();

  const token = authStore.token || sessionStorage.getItem('hcp_session') || '';
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const cols = term && term.cols >= 20 ? term.cols : 80;
  const rows = term && term.rows >= 4 ? term.rows : 24;
  const url = `${protocol}//${window.location.host}/ws/docker-exec?connectionId=${encodeURIComponent(props.connectionId)}&containerId=${encodeURIComponent(props.containerId)}&cols=${cols}&rows=${rows}${token ? `&token=${encodeURIComponent(token)}` : ''}`;

  const socket = new WebSocket(url);
  ws = socket;

  socket.onopen = () => {
    if (ws !== socket) return;
    connecting.value = false;
    connected.value = true;
    statusMessage.value = '';
    sendResize();
    term?.focus();
  };

  socket.onmessage = (event) => {
    if (ws !== socket) return;
    let message: any;
    try {
      message = JSON.parse(event.data);
    } catch {
      return;
    }
    if (message.type === 'data' && message.data) {
      term?.write(message.data);
    } else if (message.type === 'error') {
      statusError.value = message.message || 'Console error';
      term?.writeln(`\r\n\x1b[31m${statusError.value}\x1b[0m`);
    }
  };

  socket.onerror = () => {
    if (ws !== socket) return;
    statusError.value = 'Console connection error';
  };

  socket.onclose = () => {
    if (ws !== socket) return;
    connected.value = false;
    connecting.value = false;
  };
};

const initTerminal = async () => {
  await nextTick();
  if (!terminalHost.value) return;
  term = new Terminal({
    cursorBlink: true,
    convertEol: true,
    fontSize: 13,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace',
    theme: {
      background: '#0b1020',
      foreground: '#e2e8f0',
      cursor: '#93c5fd',
    },
  });
  fitAddon = new FitAddon();
  term.loadAddon(fitAddon);
  term.open(terminalHost.value);
  fitAddon.fit();
  term.onData((data) => {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify({ type: 'input', data }));
    }
  });
  // Ctrl+Shift+C/V for the clipboard; plain Ctrl+C stays SIGINT for the container shell.
  term.attachCustomKeyEventHandler((event: KeyboardEvent) => {
    const handler = handleTerminalClipboardShortcut(event, {
      getSelection: () => term?.getSelection() || '',
      writeText: (text) => navigator.clipboard.writeText(text),
      readText: () => navigator.clipboard.readText(),
      canPaste: () => !!ws && ws.readyState === WebSocket.OPEN && terminalHost.value !== null,
      paste: (text) => term?.paste(text),
      notify: (text, type) => {
        statusMessage.value = text;
        if (type === 'error') statusError.value = text;
        else statusError.value = '';
      },
    });
    return !handler;
  });
  connect();
};

const handleWindowResize = () => {
  if (!props.isOpen || !term) return;
  fitAddon?.fit();
  sendResize();
};

const uploadFile = async (event: Event) => {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;

  uploading.value = true;
  statusError.value = '';
  statusMessage.value = `Uploading ${file.name}...`;
  try {
    const form = new FormData();
    form.append('file', file);
    const res = await axios.post(`/api/v1/docker/containers/${encodeURIComponent(props.containerId)}/upload`, form, {
      params: { connectionId: props.connectionId, path: '/tmp' },
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 0,
    });
    if (res.data?.success) {
      statusMessage.value = `Saved to ${res.data.path}`;
      term?.writeln(`\r\n\x1b[36m[uploaded] ${res.data.path}\x1b[0m`);
    } else {
      statusError.value = res.data?.error || 'Upload failed';
    }
  } catch (err: any) {
    statusError.value = err.response?.data?.error || err.message || 'Upload failed';
  } finally {
    uploading.value = false;
  }
};

const close = () => {
  closeSocket();
  resetTerminal();
  emit('close');
};

watch(
  () => props.isOpen,
  async (open) => {
    if (open) {
      statusMessage.value = '';
      statusError.value = '';
      await initTerminal();
      window.addEventListener('resize', handleWindowResize);
    } else {
      window.removeEventListener('resize', handleWindowResize);
      closeSocket();
      resetTerminal();
    }
  },
);

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleWindowResize);
  closeSocket();
  resetTerminal();
});
</script>

<template>
  <div
    v-if="isOpen"
    class="fixed inset-0 z-[60] flex items-center justify-center p-3 sm:p-6 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm"
    role="dialog"
    aria-modal="true"
  >
    <div
      class="bg-white dark:bg-[#0f1422] border border-slate-200 dark:border-[#1b2234] rounded-2xl w-full max-w-4xl h-[80vh] flex flex-col shadow-2xl overflow-hidden font-sans"
    >
      <div class="flex items-center justify-between gap-3 px-4 py-3 border-b border-slate-200 dark:border-[#1b2234]">
        <div class="flex items-center gap-2 min-w-0">
          <SquareTerminal class="w-4 h-4 text-slate-500 dark:text-slate-400 shrink-0" />
          <h2 class="text-sm font-bold text-slate-900 dark:text-white truncate">{{ containerName }}</h2>
          <span
            class="px-1.5 py-0.5 rounded text-[10px] font-semibold"
            :class="
              connected
                ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                : 'bg-slate-500/10 text-slate-500 dark:text-slate-400'
            "
          >
            {{ connecting ? 'connecting' : connected ? 'connected' : 'offline' }}
          </span>
        </div>
        <div class="flex items-center gap-2 shrink-0">
          <input ref="fileInput" type="file" class="hidden" @change="uploadFile" />
          <button
            @click="fileInput?.click()"
            :disabled="uploading || !connected"
            class="inline-flex items-center gap-1.5 px-2.5 py-1.5 text-[11px] font-semibold rounded-lg border border-slate-300 dark:border-[#1e273d] text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-[#151b2a] transition cursor-pointer disabled:opacity-50"
            title="Upload a file into /tmp inside the container"
          >
            <Upload class="w-3.5 h-3.5" />
            <span>{{ uploading ? 'Uploading...' : 'Upload file' }}</span>
          </button>
          <button
            @click="connect"
            :disabled="connecting"
            class="h-8 w-8 shrink-0 rounded-lg text-slate-500 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-[#151b2a] transition cursor-pointer disabled:opacity-50 inline-flex items-center justify-center"
            title="Reconnect console"
          >
            <RefreshCw class="w-3.5 h-3.5" :class="connecting ? 'animate-spin' : ''" />
          </button>
          <button
            @click="close"
            class="h-8 w-8 shrink-0 rounded-lg text-slate-500 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-[#151b2a] transition cursor-pointer inline-flex items-center justify-center"
            title="Close console"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      <div
        v-if="statusError"
        class="px-4 py-2 text-[11px] border-b border-rose-500/20 bg-rose-500/10 text-rose-700 dark:text-rose-400"
      >
        {{ statusError }}
      </div>
      <div
        v-else-if="statusMessage"
        class="px-4 py-2 text-[11px] border-b border-slate-200 dark:border-[#1b2234] text-slate-600 dark:text-slate-300"
      >
        {{ statusMessage }}
      </div>

      <div ref="terminalHost" class="flex-1 min-h-0 bg-[#0b1020] px-2 py-2 overflow-hidden"></div>

      <div
        class="px-4 py-2 border-t border-slate-200 dark:border-[#1b2234] text-[11px] text-slate-500 dark:text-slate-400"
      >
        Uploads land in <span class="font-mono">/tmp</span> of this container. Type commands below; closing the console
        ends the shell.
      </div>
    </div>
  </div>
</template>

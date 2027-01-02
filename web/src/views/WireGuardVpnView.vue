<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import axios from '@/lib/api';
import { useAuthStore } from '../stores/auth';
import ConfirmDialog from '../components/ConfirmDialog.vue';
import EmptyState from '../components/EmptyState.vue';
import InfoButton from '../components/InfoButton.vue';
import {
  AlertCircle,
  CheckCircle2,
  Copy,
  Download,
  Eye,
  Pencil,
  Plus,
  RefreshCw,
  Save,
  ShieldCheck,
  Trash2,
  Upload,
  X,
} from 'lucide-vue-next';
import type { components } from '../types/api';

interface Peer {
  id: string;
  name: string;
  publicKey: string;
  address: string;
  allowedIps: string;
  createdAt: string;
  endpoint?: string;
  latestHandshake?: number;
  transferRx?: number;
  transferTx?: number;
  connected?: boolean;
  hasPrivateKey?: boolean;
}
interface WireGuardConfig {
  hostId: string;
  interface: string;
  address: string;
  listenPort: number;
  endpoint: string;
  dns: string;
  natEnabled: boolean;
  natInterface: string;
  mtu: number;
  clientAllowedIPs: string;
  keepalive: number;
  serverPublicKey: string;
  peers: Peer[];
  updatedAt?: string;
  installed: boolean;
  active: boolean;
  statusMessage?: string;
}
// Shape of GET /ssh-connections, generated from docs/openapi.yaml.
type RemoteHost = components['schemas']['SSHConnection'];

const authStore = useAuthStore();
const canRead = computed(() => authStore.can('wireguard_vpn', 'read'));
const canManage = computed(() => authStore.can('wireguard_vpn', 'manage'));

const hosts = ref<RemoteHost[]>([]);
const selectedHostId = ref('');
const cfg = ref<WireGuardConfig | null>(null);
const loading = ref(false);
const saving = ref(false);
const applying = ref(false);
const confirmApply = ref(false);
const notice = ref<{ type: 'success' | 'error'; message: string } | null>(null);

const peerModal = ref(false);
const peerForm = ref({
  name: '',
  address: '',
  allowedIps: '',
  publicKey: '',
  privateKey: '',
  pskMode: 'none',
  presharedKey: '',
});
const editingPeerId = ref<string | null>(null);
const savingPeer = ref(false);
interface SavedConfig {
  id: string;
  name: string;
  createdAt: string;
}
const clientModal = ref<{ peer: Peer; config: string; qr: string; template: boolean; saved: SavedConfig[] } | null>(
  null,
);
const savedConfigName = ref('');
const deleteTarget = ref<Peer | null>(null);
const deletingPeer = ref(false);

let noticeTimer: number | undefined;
const notify = (type: 'success' | 'error', message: string) => {
  notice.value = { type, message };
  window.clearTimeout(noticeTimer);
  noticeTimer = window.setTimeout(() => {
    notice.value = null;
  }, 3000);
};

const loadHosts = async () => {
  const res = await axios.get('/api/v1/ssh-connections');
  hosts.value = res.data.data || [];
  if (!selectedHostId.value && hosts.value.length) selectedHostId.value = hosts.value[0].id ?? '';
};

const load = async () => {
  if (!selectedHostId.value) return;
  loading.value = true;
  try {
    const res = await axios.get(`/api/v1/wireguard/${selectedHostId.value}`);
    cfg.value = res.data.data;
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to load WireGuard settings.');
  } finally {
    loading.value = false;
  }
};

const saveServer = async () => {
  if (!cfg.value) return;
  saving.value = true;
  notice.value = null;
  try {
    const payload = {
      interface: cfg.value.interface,
      address: cfg.value.address,
      listenPort: cfg.value.listenPort,
      endpoint: cfg.value.endpoint,
      dns: cfg.value.dns,
      natEnabled: cfg.value.natEnabled,
      natInterface: cfg.value.natInterface,
      mtu: cfg.value.mtu || 0,
      clientAllowedIPs: cfg.value.clientAllowedIPs,
      keepalive: cfg.value.keepalive || 0,
    };
    const res = await axios.put(`/api/v1/wireguard/${selectedHostId.value}/server`, payload);
    cfg.value = res.data.data;
    notify('success', 'Server settings saved.');
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to save server settings.');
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
    if (cfg.value) {
      const payload = {
        interface: cfg.value.interface,
        address: cfg.value.address,
        listenPort: cfg.value.listenPort,
        endpoint: cfg.value.endpoint,
        dns: cfg.value.dns,
        natEnabled: cfg.value.natEnabled,
        natInterface: cfg.value.natInterface,
        mtu: cfg.value.mtu || 0,
        clientAllowedIPs: cfg.value.clientAllowedIPs,
        keepalive: cfg.value.keepalive || 0,
      };
      await axios.put(`/api/v1/wireguard/${selectedHostId.value}/server`, payload);
    }
    const res = await axios.post(`/api/v1/wireguard/${selectedHostId.value}/apply`);
    notify('success', res.data.message || 'WireGuard applied.');
    await load();
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to apply WireGuard.');
  } finally {
    applying.value = false;
  }
};

const openAddPeer = () => {
  editingPeerId.value = null;
  peerForm.value = {
    name: '',
    address: '',
    allowedIps: '',
    publicKey: '',
    privateKey: '',
    pskMode: 'none',
    presharedKey: '',
  };
  peerModal.value = true;
};

const openEditPeer = (peer: Peer) => {
  editingPeerId.value = peer.id;
  peerForm.value = {
    name: peer.name,
    address: peer.address,
    allowedIps: peer.allowedIps,
    publicKey: '',
    privateKey: '',
    pskMode: 'none',
    presharedKey: '',
  };
  peerModal.value = true;
};

const savePeer = async () => {
  if (savingPeer.value) return;
  savingPeer.value = true;
  try {
    if (editingPeerId.value) {
      await axios.put(`/api/v1/wireguard/${selectedHostId.value}/peers/${editingPeerId.value}`, {
        name: peerForm.value.name,
        address: peerForm.value.address,
        allowedIps: peerForm.value.allowedIps,
      });
      peerModal.value = false;
      await load();
      notify('success', 'VPN user updated.');
      return;
    }
    const res = await axios.post(`/api/v1/wireguard/${selectedHostId.value}/peers`, peerForm.value);
    peerModal.value = false;
    await load();
    const how = peerForm.value.privateKey
      ? 'client keypair verified'
      : peerForm.value.publicKey
        ? peerForm.value.pskMode === 'none'
          ? 'public key, no preshared key'
          : 'public key'
        : 'generated client keys';
    notify('success', `VPN user "${res.data.data.name}" added (${how}).`);
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to add peer.');
  } finally {
    savingPeer.value = false;
  }
};

const listSaved = async (peerId: string): Promise<SavedConfig[]> => {
  try {
    const res = await axios.get(`/api/v1/wireguard/${selectedHostId.value}/peers/${peerId}/client-configs`);
    return res.data.data || [];
  } catch {
    return [];
  }
};

const openClient = async (peer: Peer) => {
  try {
    const [res, saved] = await Promise.all([
      axios.get(`/api/v1/wireguard/${selectedHostId.value}/peers/${peer.id}/client`),
      listSaved(peer.id),
    ]);
    savedConfigName.value = `${peer.name}-${new Date().toISOString().slice(0, 10)}`;
    clientModal.value = {
      peer,
      config: res.data.data.config,
      qr: res.data.data.qr,
      template: !!res.data.data.template,
      saved,
    };
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to build the client config.');
  }
};

const saveClientConfig = async () => {
  if (!clientModal.value) return;
  try {
    await axios.post(`/api/v1/wireguard/${selectedHostId.value}/peers/${clientModal.value.peer.id}/client-configs`, {
      name: savedConfigName.value,
    });
    clientModal.value.saved = await listSaved(clientModal.value.peer.id);
    notify('success', 'Client config saved.');
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to save the client config.');
  }
};

const downloadSaved = async (saved: SavedConfig) => {
  if (!clientModal.value) return;
  try {
    const res = await axios.get(
      `/api/v1/wireguard/${selectedHostId.value}/peers/${clientModal.value.peer.id}/client-configs/${saved.id}`,
      { responseType: 'text' },
    );
    const url = URL.createObjectURL(new Blob([res.data], { type: 'text/plain' }));
    const link = document.createElement('a');
    link.href = url;
    link.download = `${saved.name}.conf`;
    link.click();
    URL.revokeObjectURL(url);
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to download the saved config.');
  }
};

const deleteSaved = async (saved: SavedConfig) => {
  if (!clientModal.value) return;
  try {
    await axios.delete(
      `/api/v1/wireguard/${selectedHostId.value}/peers/${clientModal.value.peer.id}/client-configs/${saved.id}`,
    );
    clientModal.value.saved = await listSaved(clientModal.value.peer.id);
    notify('success', 'Saved config deleted.');
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to delete the saved config.');
  }
};

const removePeer = async () => {
  if (!deleteTarget.value || deletingPeer.value) return;
  deletingPeer.value = true;
  try {
    await axios.delete(`/api/v1/wireguard/${selectedHostId.value}/peers/${deleteTarget.value.id}`);
    deleteTarget.value = null;
    await load();
    notify('success', 'VPN user removed.');
  } catch (err: any) {
    notify('error', err.response?.data?.error || 'Failed to remove peer.');
  } finally {
    deletingPeer.value = false;
  }
};

const copyConfig = async () => {
  if (!clientModal.value) return;
  try {
    await navigator.clipboard.writeText(clientModal.value.config);
    notify('success', 'Client config copied to clipboard.');
  } catch {
    notify('error', 'Clipboard unavailable. Select the text manually.');
  }
};

const formatBytes = (n?: number) => {
  if (!n) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
};
const formatHandshake = (ts?: number) => {
  if (!ts) return 'never';
  const secs = Math.max(0, Math.floor(Date.now() / 1000) - ts);
  if (secs < 60) return `${secs}s ago`;
  if (secs < 3600) return `${Math.floor(secs / 60)}m ago`;
  if (secs < 86400) return `${Math.floor(secs / 3600)}h ago`;
  return `${Math.floor(secs / 86400)}d ago`;
};

onMounted(async () => {
  if (!canRead.value) return;
  await loadHosts();
  await load();
});
</script>

<template>
  <div class="space-y-6 max-w-7xl mx-auto font-sans">
    <div
      class="flex flex-col lg:flex-row lg:items-center justify-between gap-4 border-b border-slate-200 dark:border-[#1b2234] pb-4"
    >
      <div>
        <div class="flex items-center gap-2">
          <InfoButton
            title="WireGuard VPN"
            description="Manage the VPN interface, peers, and client configs on an SSH host registered in Connections."
          />
          <h1 class="text-xl font-bold text-slate-900 dark:text-white tracking-tight">WireGuard VPN</h1>
        </div>
        <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
          Manage the VPN interface and client peers on an SSH host from Connections.
        </p>
      </div>
      <div class="flex items-center gap-2">
        <select
          v-model="selectedHostId"
          @change="load"
          class="rounded-lg border border-slate-200 dark:border-[#1b2234] bg-white dark:bg-[#111624] px-3 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200"
          aria-label="Target SSH host from Connections"
        >
          <option v-for="h in hosts" :key="h.id" :value="h.id">{{ h.name }} ({{ h.host }})</option>
        </select>
        <button
          @click="load"
          :disabled="loading"
          class="h-8 w-8 shrink-0 rounded-lg border border-slate-200 dark:border-slate-700 text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40 inline-flex items-center justify-center"
          aria-label="Reload"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
        </button>
      </div>
    </div>

    <div
      v-if="!canRead"
      class="rounded-xl border border-slate-200 dark:border-[#293247] p-6 text-sm text-slate-500 dark:text-slate-400"
    >
      You do not have access to WireGuard VPN.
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
          WireGuard VPN targets a host registered under the Connections menu. Add an SSH Host connection first.
        </p>
        <router-link
          to="/connections?add=ssh"
          class="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-blue-500"
          >Add SSH Host Connection</router-link
        >
      </div>

      <div v-else-if="cfg" class="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <section
          class="lg:col-span-1 rounded-xl border border-slate-200 dark:border-[#293247] bg-white dark:bg-[#111624] p-4 space-y-3"
        >
          <div class="flex items-center justify-between">
            <h2 class="text-xs font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">Server</h2>
            <span
              class="inline-flex items-center gap-1 text-[11px] px-2 py-0.5 rounded-full border"
              :class="
                cfg.active
                  ? 'border-emerald-200 text-emerald-700 bg-emerald-50 dark:border-emerald-900/40 dark:bg-emerald-900/20 dark:text-emerald-300'
                  : 'border-slate-200 text-slate-600 bg-slate-50 dark:border-slate-700 dark:bg-slate-800/40 dark:text-slate-300'
              "
            >
              <ShieldCheck class="w-3.5 h-3.5" /> {{ cfg.active ? 'up' : cfg.installed ? 'down' : 'not installed' }}
            </span>
          </div>
          <label class="block text-[11px] text-slate-500 dark:text-slate-400"
            >Interface
            <input
              v-model="cfg.interface"
              :disabled="!canManage"
              class="mt-1 w-full rounded-md border border-slate-200 dark:border-slate-700 bg-transparent px-2 py-1.5 text-xs font-mono dark:text-slate-200"
            />
          </label>
          <label class="block text-[11px] text-slate-500 dark:text-slate-400"
            >Server address (CIDR)
            <input
              v-model="cfg.address"
              :disabled="!canManage"
              placeholder="10.8.0.1/24"
              class="mt-1 w-full rounded-md border border-slate-200 dark:border-slate-700 bg-transparent px-2 py-1.5 text-xs font-mono dark:text-slate-200"
            />
          </label>
          <div class="grid grid-cols-2 gap-2">
            <label class="block text-[11px] text-slate-500 dark:text-slate-400"
              >Listen port
              <input
                v-model.number="cfg.listenPort"
                type="number"
                :disabled="!canManage"
                class="mt-1 w-full rounded-md border border-slate-200 dark:border-slate-700 bg-transparent px-2 py-1.5 text-xs font-mono dark:text-slate-200"
              />
            </label>
            <label class="block text-[11px] text-slate-500 dark:text-slate-400"
              >Endpoint
              <input
                v-model="cfg.endpoint"
                :disabled="!canManage"
                placeholder="vpn.example.com:51820"
                class="mt-1 w-full rounded-md border border-slate-200 dark:border-slate-700 bg-transparent px-2 py-1.5 text-xs font-mono dark:text-slate-200"
              />
            </label>
          </div>
          <label class="block text-[11px] text-slate-500 dark:text-slate-400"
            >Client DNS
            <input
              v-model="cfg.dns"
              :disabled="!canManage"
              class="mt-1 w-full rounded-md border border-slate-200 dark:border-slate-700 bg-transparent px-2 py-1.5 text-xs font-mono dark:text-slate-200"
            />
          </label>
          <div class="grid grid-cols-2 gap-2">
            <label class="block text-[11px] text-slate-500 dark:text-slate-400"
              >MTU (0 = default)
              <input
                v-model.number="cfg.mtu"
                type="number"
                min="0"
                max="9000"
                :disabled="!canManage"
                class="mt-1 w-full rounded-md border border-slate-200 dark:border-slate-700 bg-transparent px-2 py-1.5 text-xs font-mono dark:text-slate-200"
              />
            </label>
            <label class="block text-[11px] text-slate-500 dark:text-slate-400"
              >Client keepalive (s)
              <input
                v-model.number="cfg.keepalive"
                type="number"
                min="0"
                max="65535"
                :disabled="!canManage"
                class="mt-1 w-full rounded-md border border-slate-200 dark:border-slate-700 bg-transparent px-2 py-1.5 text-xs font-mono dark:text-slate-200"
              />
            </label>
          </div>
          <label class="block text-[11px] text-slate-500 dark:text-slate-400"
            >Client AllowedIPs
            <input
              v-model="cfg.clientAllowedIPs"
              :disabled="!canManage"
              placeholder="10.8.0.0/24"
              class="mt-1 w-full rounded-md border border-slate-200 dark:border-slate-700 bg-transparent px-2 py-1.5 text-xs font-mono dark:text-slate-200"
            />
            <span class="mt-1 block text-[10px] text-slate-400"
              >Kosong = subnet VPN server. Isi 0.0.0.0/0, ::/0 hanya kalau klien harus jadi exit node (semua trafik
              lewat VPN).</span
            >
          </label>
          <label class="flex items-center gap-2 text-xs text-slate-700 dark:text-slate-300">
            <input type="checkbox" v-model="cfg.natEnabled" :disabled="!canManage" class="rounded border-slate-300" />
            NAT internet egress
          </label>
          <label v-if="cfg.natEnabled" class="block text-[11px] text-slate-500 dark:text-slate-400"
            >NAT interface
            <input
              v-model="cfg.natInterface"
              :disabled="!canManage"
              class="mt-1 w-full rounded-md border border-slate-200 dark:border-slate-700 bg-transparent px-2 py-1.5 text-xs font-mono dark:text-slate-200"
            />
          </label>
          <p v-if="cfg.serverPublicKey" class="text-[11px] text-slate-500 dark:text-slate-400 break-all">
            Server public key: <span class="font-mono">{{ cfg.serverPublicKey }}</span>
          </p>
          <p v-if="cfg.statusMessage" class="text-[11px] text-amber-600 dark:text-amber-400">{{ cfg.statusMessage }}</p>
          <div v-if="canManage" class="space-y-2 pt-1">
            <div class="grid grid-cols-2 gap-2">
              <button
                @click="saveServer"
                :disabled="saving"
                class="inline-flex items-center justify-center gap-1.5 rounded-lg border border-slate-200 dark:border-slate-700 px-3 py-1.5 text-xs font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
              >
                <Save class="w-3.5 h-3.5" /> {{ saving ? 'Saving…' : 'Save' }}
              </button>
              <button
                @click="apply"
                :disabled="applying"
                class="inline-flex items-center justify-center gap-1.5 rounded-lg bg-blue-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-blue-500 disabled:opacity-40"
              >
                <Upload class="w-3.5 h-3.5" />
                {{ applying ? 'Applying…' : confirmApply ? 'Confirm apply' : 'Save & apply' }}
              </button>
            </div>
            <p v-if="confirmApply" class="text-[11px] text-amber-600 dark:text-amber-400">
              Writes <span class="font-mono">/etc/wireguard/&lt;iface&gt;.conf</span> and restarts/syncs the interface.
              Click Confirm apply to proceed.
            </p>
          </div>
        </section>

        <section
          class="lg:col-span-2 rounded-xl border border-slate-200 dark:border-[#293247] bg-white dark:bg-[#111624] overflow-hidden"
        >
          <div class="flex items-center justify-between px-4 py-3 border-b border-slate-200 dark:border-[#293247]">
            <h2 class="text-xs font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">
              Peers ({{ cfg.peers?.length || 0 }})
            </h2>
            <button
              v-if="canManage"
              @click="openAddPeer"
              class="inline-flex items-center justify-center min-w-10 gap-1 text-xs px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800"
              aria-label="Add VPN user"
            >
              <Plus class="w-3.5 h-3.5" /> <span class="hidden sm:inline">Add VPN user</span>
            </button>
          </div>
          <EmptyState v-if="!cfg.peers?.length" compact title="No VPN users yet">
            Add a VPN user to generate a client config with an address and keys.
          </EmptyState>
          <div v-else class="overflow-x-auto max-sm:overflow-visible">
            <table class="min-w-full text-xs max-sm:block">
              <thead class="text-slate-500 dark:text-slate-400 max-sm:hidden">
                <tr class="text-left">
                  <th class="px-4 py-2 font-medium">Name</th>
                  <th class="px-4 py-2 font-medium">Address</th>
                  <th class="px-4 py-2 font-medium">Handshake</th>
                  <th class="px-4 py-2 font-medium">Transfer</th>
                  <th class="px-4 py-2 font-medium text-right">Actions</th>
                </tr>
              </thead>
              <tbody
                class="divide-y divide-slate-100 dark:divide-[#1b2234] text-slate-700 dark:text-slate-300 max-sm:block"
              >
                <tr v-for="peer in cfg.peers" :key="peer.id" class="max-sm:block max-sm:px-4 max-sm:py-2">
                  <td
                    class="px-4 py-2 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                  >
                    <span
                      class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                      >Name</span
                    >
                    <div class="flex items-center gap-2">
                      <span
                        class="w-1.5 h-1.5 rounded-full"
                        :class="peer.connected ? 'bg-emerald-500' : 'bg-slate-300 dark:bg-slate-600'"
                        aria-hidden="true"
                      ></span>
                      <span class="font-medium">{{ peer.name }}</span>
                    </div>
                  </td>
                  <td
                    class="px-4 py-2 font-mono max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                  >
                    <span
                      class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                      >Address</span
                    >
                    <div class="max-sm:min-w-0">{{ peer.address }}</div>
                  </td>
                  <td
                    class="px-4 py-2 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                  >
                    <span
                      class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                      >Handshake</span
                    >
                    <div class="max-sm:min-w-0">{{ formatHandshake(peer.latestHandshake) }}</div>
                  </td>
                  <td
                    class="px-4 py-2 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                  >
                    <span
                      class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                      >Transfer</span
                    >
                    <div class="max-sm:min-w-0">
                      {{ formatBytes(peer.transferRx) }} / {{ formatBytes(peer.transferTx) }}
                    </div>
                  </td>
                  <td
                    class="px-4 py-2 max-sm:flex max-sm:w-auto max-sm:items-start max-sm:justify-between max-sm:gap-3 max-sm:px-0 max-sm:py-1 max-sm:text-right max-sm:whitespace-normal"
                  >
                    <span
                      class="hidden max-sm:inline max-sm:shrink-0 max-sm:text-[10px] max-sm:font-semibold max-sm:uppercase max-sm:tracking-wider max-sm:text-slate-400"
                      >Actions</span
                    >
                    <div class="flex flex-wrap items-center justify-end gap-1">
                      <button
                        v-if="canManage"
                        @click="openClient(peer)"
                        class="h-8 w-8 shrink-0 rounded-md text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 inline-flex items-center justify-center"
                        aria-label="View client config"
                      >
                        <Eye class="w-3.5 h-3.5" />
                      </button>
                      <button
                        v-if="canManage"
                        @click="openEditPeer(peer)"
                        class="h-8 w-8 shrink-0 rounded-md text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 inline-flex items-center justify-center"
                        aria-label="Edit VPN user"
                      >
                        <Pencil class="w-3.5 h-3.5" />
                      </button>
                      <button
                        v-if="canManage"
                        @click="deleteTarget = peer"
                        class="h-8 w-8 shrink-0 rounded-md text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-900/20 inline-flex items-center justify-center"
                        aria-label="Remove peer"
                      >
                        <Trash2 class="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </div>
    </template>

    <div
      v-if="peerModal"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm"
      @click.self="peerModal = false"
    >
      <div
        class="w-full max-w-md rounded-2xl bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] p-5 space-y-4 shadow-2xl"
      >
        <div class="flex items-center justify-between">
          <h2 class="text-sm font-bold text-slate-900 dark:text-white">
            {{ editingPeerId ? 'Edit VPN user' : 'Add VPN user' }}
          </h2>
          <button
            @click="peerModal = false"
            class="h-8 w-8 shrink-0 rounded-lg text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 inline-flex items-center justify-center"
            aria-label="Close"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>
        <label class="block text-[11px] font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400"
          >Name
          <input
            v-model="peerForm.name"
            placeholder="phone-budi"
            class="mt-1 w-full rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-2 text-xs dark:text-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-400"
          />
        </label>
        <label class="block text-[11px] font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400"
          >Address (optional, auto from server subnet)
          <input
            v-model="peerForm.address"
            placeholder="10.8.0.2/32"
            class="mt-1 w-full rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-2 text-xs font-mono dark:text-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-400"
          />
        </label>
        <label class="block text-[11px] font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400"
          >Allowed IPs (optional, defaults to the address)
          <input
            v-model="peerForm.allowedIps"
            placeholder="10.8.0.2/32"
            class="mt-1 w-full rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-2 text-xs font-mono dark:text-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-400"
          />
        </label>
        <template v-if="!editingPeerId">
          <label class="block text-[11px] font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400"
            >Client public key (optional)
            <input
              v-model="peerForm.publicKey"
              placeholder="paste the client's WireGuard public key"
              class="mt-1 w-full rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-2 text-xs font-mono dark:text-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-400"
            />
          </label>
          <label class="block text-[11px] font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400"
            >Client private key (optional)
            <input
              v-model="peerForm.privateKey"
              type="password"
              autocomplete="off"
              placeholder="paste the client's private key to store the full pair"
              class="mt-1 w-full rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-2 text-xs font-mono dark:text-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-400"
            />
          </label>
          <p class="text-[11px] text-slate-500 dark:text-slate-400">
            Leave both keys empty to generate a client keypair here (downloadable .conf + QR). Fill the public key only
            to register a client that keeps its private key (template .conf). Fill the private key to derive and verify
            the public key; the pair is stored so .conf snapshots can be regenerated.
          </p>
          <label class="block text-[11px] font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400"
            >Preshared key
            <select
              v-model="peerForm.pskMode"
              class="mt-1 w-full rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-2 text-xs dark:text-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-400"
            >
              <option value="none">None (recommended)</option>
              <option value="generate">Generate new key</option>
              <option value="existing">Use existing client key</option>
            </select>
          </label>
          <label
            v-if="peerForm.pskMode === 'existing'"
            class="block text-[11px] font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400"
            >Client preshared key
            <input
              v-model="peerForm.presharedKey"
              type="password"
              autocomplete="off"
              placeholder="paste the client's preshared key"
              class="mt-1 w-full rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-2 text-xs font-mono dark:text-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-400"
            />
          </label>
          <p v-if="peerForm.pskMode === 'generate'" class="text-[11px] text-amber-600 dark:text-amber-400">
            The generated key only works once the client also installs it. With a pasted public key no .conf is
            produced, so prefer None or an existing key.
          </p>
        </template>
        <p v-else class="text-[11px] text-slate-500 dark:text-slate-400">
          Keys are fixed for a peer. To rotate keys, remove this peer and add it again.
        </p>
        <div class="flex items-center justify-end gap-2 pt-1">
          <button
            :disabled="savingPeer"
            @click="peerModal = false"
            class="px-3 py-1.5 rounded-lg text-xs font-semibold text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white disabled:opacity-50"
          >
            Cancel
          </button>
          <button
            :disabled="savingPeer"
            @click="savePeer"
            class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-xs font-semibold disabled:opacity-70 disabled:cursor-not-allowed"
          >
            <RefreshCw v-if="savingPeer" class="w-3.5 h-3.5 animate-spin" />
            {{ savingPeer ? (editingPeerId ? 'Saving…' : 'Adding…') : editingPeerId ? 'Save changes' : 'Add peer' }}
          </button>
        </div>
      </div>
    </div>

    <div
      v-if="clientModal"
      class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm"
      @click.self="clientModal = null"
    >
      <div
        class="w-full max-w-lg rounded-2xl bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] p-5 space-y-4 shadow-2xl"
      >
        <div class="flex items-center justify-between">
          <h2 class="text-sm font-bold text-slate-900 dark:text-white">Client config — {{ clientModal.peer.name }}</h2>
          <button
            @click="clientModal = null"
            class="h-8 w-8 shrink-0 rounded-lg text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 inline-flex items-center justify-center"
            aria-label="Close"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>
        <img
          v-if="clientModal.qr"
          :src="clientModal.qr"
          alt="WireGuard QR code"
          class="mx-auto w-56 h-56 rounded-lg bg-white p-2"
        />
        <p
          v-else
          class="rounded-lg border border-amber-300/60 dark:border-amber-500/40 bg-amber-50 dark:bg-amber-500/10 px-3 py-2 text-[11px] text-amber-700 dark:text-amber-300"
        >
          Template only: the client private key is not stored here (imported or added by public key). On the client run
          <code>wg genkey</code> and replace <code>&lt;PASTE_CLIENT_PRIVATE_KEY&gt;</code> before use.
        </p>
        <textarea
          :value="clientModal.config"
          readonly
          rows="10"
          spellcheck="false"
          class="w-full rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-[#0b0f18] p-3 font-mono text-[11px] text-slate-800 dark:text-slate-200"
        ></textarea>
        <div
          v-if="!clientModal.template"
          class="rounded-lg border border-slate-200 dark:border-slate-700 p-3 space-y-2"
        >
          <p class="text-[11px] font-semibold text-slate-700 dark:text-slate-300">Saved copies</p>
          <div class="flex items-center gap-2">
            <input
              v-model="savedConfigName"
              placeholder="laptop-budi"
              class="flex-1 rounded-md border border-slate-200 dark:border-slate-700 bg-transparent px-2 py-1.5 text-xs dark:text-slate-200"
            />
            <button
              @click="saveClientConfig"
              class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-md bg-blue-600 hover:bg-blue-500 text-white text-xs font-semibold"
            >
              <Save class="w-3.5 h-3.5" /> Save
            </button>
          </div>
          <ul v-if="clientModal.saved.length" class="divide-y divide-slate-100 dark:divide-slate-800">
            <li
              v-for="saved in clientModal.saved"
              :key="saved.id"
              class="flex items-center justify-between gap-2 py-1.5 text-[11px]"
            >
              <span class="truncate text-slate-700 dark:text-slate-300">{{ saved.name }}</span>
              <span class="flex items-center gap-1 shrink-0">
                <button
                  @click="downloadSaved(saved)"
                  class="h-8 w-8 shrink-0 rounded text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 inline-flex items-center justify-center"
                  aria-label="Download saved config"
                >
                  <Download class="w-3.5 h-3.5" />
                </button>
                <button
                  @click="deleteSaved(saved)"
                  class="h-8 w-8 shrink-0 rounded text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-500/10 inline-flex items-center justify-center"
                  aria-label="Delete saved config"
                >
                  <Trash2 class="w-3.5 h-3.5" />
                </button>
              </span>
            </li>
          </ul>
          <p v-else class="text-[11px] text-slate-500 dark:text-slate-400">No saved copies yet.</p>
        </div>
        <div class="flex items-center justify-end gap-2">
          <button
            @click="copyConfig"
            class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-semibold text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <Copy class="w-3.5 h-3.5" /> Copy
          </button>
          <a
            :href="`data:text/plain;charset=utf-8,${encodeURIComponent(clientModal.config)}`"
            :download="`${clientModal.peer.name}.conf${clientModal.template ? '.template' : ''}`"
            class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-xs font-semibold"
            ><Download class="w-3.5 h-3.5" /> Download {{ clientModal.template ? '.conf.template' : '.conf' }}</a
          >
        </div>
      </div>
    </div>

    <ConfirmDialog
      :open="!!deleteTarget"
      title="Remove VPN user?"
      confirm-label="Confirm Delete"
      busy-label="Removing…"
      :busy="deletingPeer"
      @cancel="deleteTarget = null"
      @confirm="removePeer"
    >
      Are you sure you want to remove
      <strong class="text-slate-800 dark:text-slate-200">{{ deleteTarget?.name }}</strong>? The client loses access
      immediately. This action cannot be undone.
    </ConfirmDialog>
  </div>
</template>

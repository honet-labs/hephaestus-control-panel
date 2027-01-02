<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch } from 'vue';
import axios from '@/lib/api';
import { useAuthStore } from '../stores/auth';
import InfoButton from '../components/InfoButton.vue';
import {
  Play,
  Pause,
  Plus,
  Trash2,
  Edit2,
  Maximize2,
  Minimize2,
  ChevronLeft,
  ChevronRight,
  ExternalLink,
  RotateCw,
  X,
  Globe,
  Sliders,
  Monitor,
  Check,
  AlertTriangle,
  HelpCircle,
  Copy,
  Eye,
  EyeOff,
} from 'lucide-vue-next';

interface EmbedItem {
  id: string;
  name: string;
  url: string;
  interval: number; // in seconds (e.g. 15)
  zoom: number; // in percentage (e.g. 100, 90, 80)
  isActive: boolean;
  createdAt?: string;
}

const authStore = useAuthStore();
const canManage = computed(() => authStore.can('slideshow', 'manage'));

const activeTab = ref<'viewer' | 'manage'>('viewer');
const embedList = ref<EmbedItem[]>([]);
const loading = ref(false);

// Private Network Access (PNA) Detection & Help Modal
const showPnaHelpModal = ref(false);
const copiedFlag = ref<string | null>(null);

const isPrivateIpOrHost = (urlStr: string): boolean => {
  try {
    const urlObj = new URL(urlStr);
    const hostname = urlObj.hostname;
    if (hostname === 'localhost' || hostname === '127.0.0.1' || hostname.endsWith('.local')) return true;
    // 10.0.0.0/8
    if (/^10\.\d{1,3}\.\d{1,3}\.\d{1,3}$/.test(hostname)) return true;
    // 192.168.0.0/16
    if (/^192\.168\.\d{1,3}\.\d{1,3}$/.test(hostname)) return true;
    // 172.16.0.0 - 172.31.255.255
    const match172 = hostname.match(/^172\.(\d{1,3})\.\d{1,3}\.\d{1,3}$/);
    if (match172) {
      const secondOctet = parseInt(match172[1], 10);
      if (secondOctet >= 16 && secondOctet <= 31) return true;
    }
    return false;
  } catch {
    return false;
  }
};

const isCurrentHostPublic = computed(() => {
  return !isPrivateIpOrHost(window.location.origin);
});

// Viewer / Player State
const currentActiveIndex = ref<number>(0);
const isAutoRotating = ref<boolean>(true);
const isFullscreen = ref<boolean>(false);
const progressPercent = ref<number>(0);
const iframeKey = ref<number>(0);

// Auto-hide Controls State (for immersive Slideshow / NOC Presentation)
const isControlsVisible = ref<boolean>(true);
const autoHideEnabled = ref<boolean>(true);
let inactivityTimer: any = null;
const INACTIVITY_DELAY = 3000; // 3 seconds

const showControls = () => {
  isControlsVisible.value = true;
  resetInactivityTimer();
};

const resetInactivityTimer = () => {
  if (inactivityTimer) clearTimeout(inactivityTimer);
  if (!autoHideEnabled.value || activeTab.value !== 'viewer') {
    isControlsVisible.value = true;
    return;
  }
  inactivityTimer = setTimeout(() => {
    if (activeTab.value === 'viewer' && autoHideEnabled.value && activeEmbeds.value.length > 0) {
      isControlsVisible.value = false;
    }
  }, INACTIVITY_DELAY);
};

const onUserActivity = () => {
  if (!isControlsVisible.value) {
    isControlsVisible.value = true;
  }
  resetInactivityTimer();
};

const toggleAutoHide = () => {
  autoHideEnabled.value = !autoHideEnabled.value;
  if (!autoHideEnabled.value) {
    isControlsVisible.value = true;
    if (inactivityTimer) clearTimeout(inactivityTimer);
  } else {
    resetInactivityTimer();
  }
};

let progressTimer: any = null;

// Modal State (Add / Edit Embed URL)
const isModalOpen = ref(false);
const editingId = ref<string | null>(null);
const form = ref<{
  name: string;
  url: string;
  interval: number;
  zoom: number;
  isActive: boolean;
}>({
  name: '',
  url: '',
  interval: 15,
  zoom: 100,
  isActive: true,
});

// Active items participating in rotation
const activeEmbeds = computed(() => {
  return embedList.value.filter((item) => item.isActive && item.url);
});

const currentEmbed = computed<EmbedItem | null>(() => {
  if (activeEmbeds.value.length === 0) return null;
  const safeIdx = Math.max(0, Math.min(currentActiveIndex.value, activeEmbeds.value.length - 1));
  return activeEmbeds.value[safeIdx] || null;
});

const isCurrentEmbedPnaRisky = computed(() => {
  if (!currentEmbed.value?.url) return false;
  return isCurrentHostPublic.value && isPrivateIpOrHost(currentEmbed.value.url);
});

const copyFlagUrl = async (flagUrl: string) => {
  try {
    await navigator.clipboard.writeText(flagUrl);
    copiedFlag.value = flagUrl;
    setTimeout(() => {
      copiedFlag.value = null;
    }, 2500);
  } catch (e) {
    console.error('Failed to copy', e);
  }
};

// Load Embed URLs from backend
const fetchEmbeds = async () => {
  loading.value = true;
  try {
    const res = await axios.get('/api/v1/monitoring-views');
    if (res.data?.success && Array.isArray(res.data.data)) {
      embedList.value = res.data.data.map((item: any) => {
        let meta: any = {};
        if (typeof item.panels === 'object' && item.panels !== null) {
          meta = item.panels;
        }
        return {
          id: item.id,
          name: item.name,
          url: meta.url || item.description || '',
          interval: item.interval > 0 ? item.interval : 15,
          zoom: meta.zoom || 100,
          isActive: meta.isActive !== false,
          createdAt: item.createdAt,
        };
      });
    } else {
      embedList.value = [];
    }

    if (currentActiveIndex.value >= activeEmbeds.value.length) {
      currentActiveIndex.value = 0;
    }
  } catch (err) {
    console.error('Failed to load embed URLs:', err);
    embedList.value = [];
  } finally {
    loading.value = false;
  }
};

// Open Add Modal
const openAddModal = () => {
  editingId.value = null;
  form.value = {
    name: '',
    url: '',
    interval: 15,
    zoom: 100,
    isActive: true,
  };
  isModalOpen.value = true;
};

// Open Edit Modal
const openEditModal = (item: EmbedItem) => {
  editingId.value = item.id;
  form.value = {
    name: item.name,
    url: item.url,
    interval: item.interval,
    zoom: item.zoom || 100,
    isActive: item.isActive,
  };
  isModalOpen.value = true;
};

// Save Embed URL
const saveEmbedUrl = async () => {
  if (!form.value.name.trim() || !form.value.url.trim()) {
    alert('Please enter both a Name and a valid Embed URL.');
    return;
  }

  // Ensure protocol
  let cleanUrl = form.value.url.trim();
  if (!cleanUrl.startsWith('http://') && !cleanUrl.startsWith('https://') && !cleanUrl.startsWith('/')) {
    cleanUrl = 'https://' + cleanUrl;
  }

  const payload = {
    id: editingId.value || `embed-${Date.now()}`,
    name: form.value.name.trim(),
    description: cleanUrl,
    interval: form.value.interval > 0 ? form.value.interval : 15,
    mode: 'embed',
    panels: {
      url: cleanUrl,
      zoom: form.value.zoom || 100,
      isActive: form.value.isActive,
    },
  };

  try {
    const res = await axios.post('/api/v1/monitoring-views', payload);
    if (res.data?.success) {
      isModalOpen.value = false;
      await fetchEmbeds();
      if (activeEmbeds.value.length > 0 && activeTab.value === 'viewer') {
        resetTimer();
      }
    }
  } catch (err: any) {
    alert(`Failed to save Embed URL: ${err.response?.data?.error || err.message}`);
  }
};

// Delete Embed URL
const deleteEmbed = async (id: string) => {
  if (!confirm('Are you sure you want to delete this Embed URL?')) return;
  try {
    await axios.delete(`/api/v1/monitoring-views/${id}`);
    await fetchEmbeds();
    resetTimer();
  } catch (err: any) {
    alert(`Failed to delete: ${err.response?.data?.error || err.message}`);
  }
};

// Toggle active status in rotation
const toggleItemActive = async (item: EmbedItem) => {
  item.isActive = !item.isActive;
  const payload = {
    id: item.id,
    name: item.name,
    description: item.url,
    interval: item.interval,
    mode: 'embed',
    panels: {
      url: item.url,
      zoom: item.zoom,
      isActive: item.isActive,
    },
  };
  try {
    await axios.post('/api/v1/monitoring-views', payload);
    await fetchEmbeds();
    resetTimer();
  } catch (err) {
    console.error('Failed to update active state:', err);
  }
};

// Rotation controls
const nextEmbed = () => {
  if (activeEmbeds.value.length <= 1) return;
  currentActiveIndex.value = (currentActiveIndex.value + 1) % activeEmbeds.value.length;
  resetTimer();
};

const prevEmbed = () => {
  if (activeEmbeds.value.length <= 1) return;
  currentActiveIndex.value = (currentActiveIndex.value - 1 + activeEmbeds.value.length) % activeEmbeds.value.length;
  resetTimer();
};

const selectEmbed = (idx: number) => {
  currentActiveIndex.value = idx;
  showControls();
  resetTimer();
};

const toggleAutoRotate = () => {
  isAutoRotating.value = !isAutoRotating.value;
  showControls();
  if (isAutoRotating.value) {
    startRotationTimer();
  } else {
    clearTimer();
  }
};

const refreshCurrentIframe = () => {
  iframeKey.value++;
  showControls();
  resetTimer();
};

const clearTimer = () => {
  if (progressTimer) clearInterval(progressTimer);
  progressPercent.value = 0;
};

const resetTimer = () => {
  clearTimer();
  if (isAutoRotating.value && activeEmbeds.value.length > 1) {
    startRotationTimer();
  }
};

const startRotationTimer = () => {
  clearTimer();
  if (!currentEmbed.value || activeEmbeds.value.length <= 1) return;

  const durationSec = currentEmbed.value.interval || 15;
  const totalMs = durationSec * 1000;
  const stepMs = 100;
  let elapsed = 0;

  progressTimer = setInterval(() => {
    elapsed += stepMs;
    progressPercent.value = Math.min(100, (elapsed / totalMs) * 100);
    if (elapsed >= totalMs) {
      clearInterval(progressTimer);
      nextEmbed();
    }
  }, stepMs);
};

const onFullscreenChange = () => {
  isFullscreen.value = !!document.fullscreenElement;
  showControls();
};

const toggleFullscreen = () => {
  const el = document.getElementById('embed-slideshow-container');
  if (!el) return;
  showControls();
  if (!document.fullscreenElement) {
    el.requestFullscreen()
      .then(() => {
        isFullscreen.value = true;
        showControls();
      })
      .catch(() => {});
  } else {
    document
      .exitFullscreen()
      .then(() => {
        isFullscreen.value = false;
        showControls();
      })
      .catch(() => {});
  }
};

const openInNewTab = (url?: string) => {
  const target = url || currentEmbed.value?.url;
  if (target) {
    window.open(target, '_blank');
  }
};

// Keyboard navigation
const handleKeyDown = (e: KeyboardEvent) => {
  if (activeTab.value !== 'viewer') return;
  onUserActivity();
  if (e.key === ' ' && e.target === document.body) {
    e.preventDefault();
    toggleAutoRotate();
  } else if (e.key === 'ArrowRight') {
    nextEmbed();
    showControls();
  } else if (e.key === 'ArrowLeft') {
    prevEmbed();
    showControls();
  }
};

watch(activeTab, (newTab) => {
  if (newTab === 'viewer') {
    resetTimer();
    showControls();
  } else {
    clearTimer();
    isControlsVisible.value = true;
    if (inactivityTimer) clearTimeout(inactivityTimer);
  }
});

onMounted(async () => {
  await fetchEmbeds();
  if (activeEmbeds.value.length > 1) {
    startRotationTimer();
  }
  window.addEventListener('keydown', handleKeyDown);
  window.addEventListener('mousemove', onUserActivity);
  window.addEventListener('touchstart', onUserActivity);
  document.addEventListener('fullscreenchange', onFullscreenChange);
  resetInactivityTimer();
});

onUnmounted(() => {
  clearTimer();
  if (inactivityTimer) clearTimeout(inactivityTimer);
  window.removeEventListener('keydown', handleKeyDown);
  window.removeEventListener('mousemove', onUserActivity);
  window.removeEventListener('touchstart', onUserActivity);
  document.removeEventListener('fullscreenchange', onFullscreenChange);
});
</script>

<template>
  <div
    id="embed-slideshow-container"
    class="h-full flex flex-col font-sans select-none bg-[#090d16] text-white relative overflow-hidden"
    @mousemove="onUserActivity"
  >
    <!-- Top Invisible Hover Zone to immediately reveal controls on mouse move to top -->
    <div
      v-if="activeTab === 'viewer' && autoHideEnabled"
      @mouseenter="showControls"
      @mousemove="showControls"
      class="absolute top-0 left-0 right-0 h-6 z-40 cursor-pointer pointer-events-auto"
      title="Hover to reveal slideshow controls"
    ></div>

    <!-- Top Bar -->
    <div
      :class="[
        activeTab === 'viewer'
          ? 'absolute top-0 left-0 right-0 z-40 bg-[#13161f]/95 backdrop-blur-md border-b border-slate-800/80 shadow-2xl transition-all duration-500 ease-in-out'
          : 'px-4 py-3 bg-[#13161f] border-b border-slate-800 shrink-0',
        activeTab === 'viewer' && autoHideEnabled && !isControlsVisible
          ? '-translate-y-full opacity-0 pointer-events-none'
          : 'translate-y-0 opacity-100 pointer-events-auto',
        'px-4 py-3 flex flex-wrap items-center justify-between gap-3',
      ]"
      @mouseenter="showControls"
    >
      <!-- Title & Tab Switcher -->
      <div class="flex items-center gap-2 sm:gap-4 min-w-0">
        <div class="flex items-center gap-2">
          <Monitor class="w-5 h-5 text-brand-400" />
          <InfoButton title="Slide Show" description="Create and display embeddable monitoring slideshows." />
          <h1 class="hidden sm:block text-sm font-bold text-white tracking-wide">Slide Show (Embed URL)</h1>
        </div>

        <div class="flex items-center bg-[#090d16] p-0.5 rounded-lg border border-slate-800 text-xs font-semibold">
          <button
            @click="activeTab = 'viewer'"
            :aria-label="`Embed Viewer (${activeEmbeds.length})`"
            :class="[
              activeTab === 'viewer' ? 'bg-blue-600 text-white shadow-sm' : 'text-slate-400 hover:text-white',
              'px-3 h-8 rounded-md transition flex items-center gap-1.5',
            ]"
          >
            <Globe class="w-3.5 h-3.5" />
            <span class="hidden sm:inline">Embed Viewer ({{ activeEmbeds.length }})</span>
          </button>

          <button
            v-if="canManage"
            @click="activeTab = 'manage'"
            :aria-label="`Manage URLs (${embedList.length})`"
            :class="[
              activeTab === 'manage' ? 'bg-blue-600 text-white shadow-sm' : 'text-slate-400 hover:text-white',
              'px-3 h-8 rounded-md transition flex items-center gap-1.5',
            ]"
          >
            <Sliders class="w-3.5 h-3.5" />
            <span class="hidden sm:inline">Manage URLs ({{ embedList.length }})</span>
          </button>
        </div>
      </div>

      <!-- Viewer Controls (When on Viewer tab and has embeds) -->
      <div v-if="activeTab === 'viewer' && activeEmbeds.length > 0" class="flex items-center gap-2 text-xs">
        <!-- URL Selector Dropdown -->
        <select
          :value="currentActiveIndex"
          @change="selectEmbed(Number(($event.target as HTMLSelectElement).value))"
          class="bg-[#090d16] border border-slate-700 rounded-lg px-2.5 py-1.5 text-xs text-white font-medium focus:outline-none focus:border-brand-500 max-w-[220px] truncate"
        >
          <option v-for="(item, idx) in activeEmbeds" :key="item.id" :value="idx">
            {{ idx + 1 }}. {{ item.name }} ({{ item.interval }}s)
          </option>
        </select>

        <!-- Previous / Next -->
        <div class="flex items-center bg-[#090d16] border border-slate-700 rounded-lg p-0.5">
          <button
            @click="prevEmbed"
            :disabled="activeEmbeds.length <= 1"
            class="h-8 w-8 shrink-0 rounded text-slate-300 hover:text-white hover:bg-slate-800 disabled:opacity-30 transition inline-flex items-center justify-center"
            title="Previous URL (Left Arrow)"
          >
            <ChevronLeft class="w-3.5 h-3.5" />
          </button>

          <button
            @click="toggleAutoRotate"
            :disabled="activeEmbeds.length <= 1"
            :class="[
              isAutoRotating
                ? 'text-slate-200 bg-slate-800 border border-slate-700'
                : 'text-slate-400 hover:text-white',
              'px-2 h-8 rounded text-[11px] font-bold flex items-center gap-1 transition',
            ]"
            :title="isAutoRotating ? 'Pause Rotation (Space)' : 'Play Auto-Rotation (Space)'"
          >
            <Pause v-if="isAutoRotating" class="w-3.5 h-3.5 fill-current" />
            <Play v-else class="w-3.5 h-3.5 fill-current" />
            <span>{{ isAutoRotating ? 'Auto' : 'Paused' }}</span>
          </button>

          <button
            @click="nextEmbed"
            :disabled="activeEmbeds.length <= 1"
            class="h-8 w-8 shrink-0 rounded text-slate-300 hover:text-white hover:bg-slate-800 disabled:opacity-30 transition inline-flex items-center justify-center"
            title="Next URL (Right Arrow)"
          >
            <ChevronRight class="w-3.5 h-3.5" />
          </button>
        </div>

        <!-- Reload Current Iframe -->
        <button
          @click="refreshCurrentIframe"
          class="h-8 w-8 shrink-0 rounded-lg bg-[#090d16] hover:bg-slate-800 border border-slate-700 text-slate-300 transition inline-flex items-center justify-center"
          title="Reload Iframe"
        >
          <RotateCw class="w-3.5 h-3.5" />
        </button>

        <!-- Open in New Tab -->
        <button
          @click="openInNewTab()"
          class="h-8 w-8 shrink-0 rounded-lg bg-[#090d16] hover:bg-slate-800 border border-slate-700 text-slate-300 transition inline-flex items-center justify-center"
          title="Open in New Tab"
        >
          <ExternalLink class="w-3.5 h-3.5" />
        </button>

        <!-- Auto-Hide Controls Toggle Button -->
        <button
          @click="toggleAutoHide"
          :class="[
            autoHideEnabled
              ? 'text-slate-200 bg-slate-800 border-slate-600'
              : 'text-slate-400 hover:text-white border-slate-700 bg-[#090d16]',
            'px-2 py-1.5 rounded-lg border text-xs font-semibold transition flex items-center gap-1.5',
          ]"
          :title="
            autoHideEnabled
              ? 'Auto-Hide Controls: Active (Header and toolbar hide automatically after 3 seconds)'
              : 'Auto-Hide Controls: Disabled (Header always visible)'
          "
        >
          <EyeOff v-if="autoHideEnabled" class="w-3.5 h-3.5 text-slate-300" />
          <Eye v-else class="w-3.5 h-3.5 text-slate-400" />
          <span class="hidden xl:inline text-[11px]">{{ autoHideEnabled ? 'Auto-Hide' : 'Pinned' }}</span>
        </button>

        <!-- If PNA Risky, show Help Button -->
        <button
          v-if="isCurrentEmbedPnaRisky"
          @click="showPnaHelpModal = true"
          class="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 border border-slate-700 text-slate-300 text-xs font-semibold transition"
          title="Guide to resolve browser connection blocked message"
        >
          <AlertTriangle class="w-3.5 h-3.5 text-slate-400" />
          <span class="hidden md:inline">Fix Browser Blocked</span>
        </button>

        <!-- Full Screen Button -->
        <button
          @click="toggleFullscreen"
          class="flex items-center justify-center min-w-10 gap-1.5 px-3 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-500 text-white font-bold transition shadow cursor-pointer"
          :title="isFullscreen ? 'Exit Full Screen' : 'Toggle Full Screen (F11)'"
          :aria-label="isFullscreen ? 'Exit' : 'Full Screen'"
        >
          <Maximize2 v-if="!isFullscreen" class="w-3.5 h-3.5" />
          <Minimize2 v-else class="w-3.5 h-3.5" />
          <span class="hidden sm:inline">{{ isFullscreen ? 'Exit' : 'Full Screen' }}</span>
        </button>
      </div>

      <!-- Actions on Manage Tab -->
      <div v-if="activeTab === 'manage'" class="flex items-center gap-2">
        <button
          @click="fetchEmbeds"
          class="h-8 w-8 shrink-0 rounded-lg bg-[#20242e] hover:bg-slate-700 text-slate-300 border border-slate-700 transition inline-flex items-center justify-center"
          title="Refresh List"
          aria-label="Refresh List"
        >
          <RotateCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
        </button>

        <button
          @click="openAddModal"
          class="flex items-center justify-center min-w-10 gap-1.5 px-3.5 py-1.5 rounded-lg text-xs font-bold bg-blue-600 hover:bg-blue-500 text-white shadow-lg transition"
          aria-label="ADD EMBED URL"
        >
          <Plus class="w-3.5 h-3.5" />
          <span class="hidden sm:inline">ADD EMBED URL</span>
        </button>
      </div>
    </div>

    <!-- Top Countdown Progress Bar (When Auto-Rotating) -->
    <div
      v-if="activeTab === 'viewer' && isAutoRotating && activeEmbeds.length > 1"
      :class="[
        'w-full h-1 bg-slate-900/60 z-50 transition-all duration-500 ease-in-out',
        activeTab === 'viewer' ? 'absolute top-0 left-0 right-0' : 'shrink-0',
        activeTab === 'viewer' && autoHideEnabled && !isControlsVisible ? 'opacity-30' : 'opacity-100',
      ]"
    >
      <div
        class="h-full bg-gradient-to-r from-blue-500 via-sky-400 to-emerald-400 transition-all duration-100 ease-linear"
        :style="{ width: `${progressPercent}%` }"
      ></div>
    </div>

    <!-- ============================================================= -->
    <!-- TAB 1: EMBED VIEWER (LIVE ROTATING IFRAME) -->
    <!-- ============================================================= -->
    <div v-if="activeTab === 'viewer'" class="flex-1 relative w-full h-full overflow-hidden bg-[#05070d]">
      <!-- When URL is available -->
      <template v-if="currentEmbed && currentEmbed.url">
        <iframe
          :key="`${currentEmbed.id}-${iframeKey}`"
          :src="currentEmbed.url"
          class="w-full h-full border-0 bg-[#090d16]"
          allow="fullscreen; clipboard-read; clipboard-write; camera; microphone"
          :style="{
            transform: currentEmbed.zoom && currentEmbed.zoom !== 100 ? `scale(${currentEmbed.zoom / 100})` : 'none',
            transformOrigin: 'top left',
            width: currentEmbed.zoom && currentEmbed.zoom !== 100 ? `${(100 / currentEmbed.zoom) * 100}%` : '100%',
            height: currentEmbed.zoom && currentEmbed.zoom !== 100 ? `${(100 / currentEmbed.zoom) * 100}%` : '100%',
          }"
        ></iframe>

        <!-- Bottom Float Indicator Bar -->
        <div
          :class="[
            'absolute bottom-3 left-4 z-30 bg-[#13161f]/90 backdrop-blur-md border border-slate-700/80 rounded-xl px-3 py-1.5 text-xs text-slate-300 flex items-center gap-2.5 shadow-xl transition-all duration-500 ease-in-out',
            activeTab === 'viewer' && autoHideEnabled && !isControlsVisible
              ? 'translate-y-12 opacity-0 pointer-events-none'
              : 'translate-y-0 opacity-100 pointer-events-auto',
          ]"
          @mouseenter="showControls"
        >
          <span class="w-2 h-2 rounded-full bg-emerald-500 shrink-0"></span>
          <span class="font-bold text-white truncate max-w-[200px]">{{ currentEmbed.name }}</span>
          <span class="text-[11px] text-slate-400 font-mono truncate max-w-xs">{{ currentEmbed.url }}</span>
          <span
            class="text-[10px] font-mono px-1.5 py-0.5 rounded bg-slate-800 text-slate-300 font-semibold border border-slate-700/60 shrink-0"
          >
            {{ currentActiveIndex + 1 }} / {{ activeEmbeds.length }}
          </span>

          <!-- Open directly in new tab -->
          <button
            @click="openInNewTab()"
            class="ml-1 px-2 py-0.5 hover:bg-slate-700 rounded text-slate-300 hover:text-white transition flex items-center gap-1 text-[11px] border border-slate-700"
            title="Open this URL directly in a new tab"
          >
            <ExternalLink class="w-3 h-3 text-slate-400" />
            <span class="hidden sm:inline">Open in New Tab</span>
          </button>

          <!-- PNA Warning Button -->
          <button
            v-if="isCurrentEmbedPnaRisky"
            @click="showPnaHelpModal = true"
            class="ml-1 px-2 py-0.5 rounded bg-slate-800 hover:bg-slate-700 text-slate-300 border border-slate-700 text-[11px] font-semibold flex items-center gap-1 transition"
            title="Connection blocked by browser due to accessing local IP from public IP? Click for resolution guide"
          >
            <AlertTriangle class="w-3.5 h-3.5 text-slate-400 shrink-0" />
            <span class="hidden sm:inline">Browser Blocked? (Fix)</span>
            <span class="sm:hidden">Blocked Fix</span>
          </button>
        </div>

        <!-- Subtle Ambient Show Controls Button (when controls are hidden in viewer mode) -->
        <button
          v-if="activeTab === 'viewer' && autoHideEnabled && !isControlsVisible"
          @click="showControls"
          class="absolute top-3 right-4 z-30 px-3 py-1.5 rounded-xl bg-[#13161f]/70 hover:bg-[#13161f]/95 border border-slate-800/80 backdrop-blur-md text-[11px] text-slate-300 hover:text-white flex items-center gap-1.5 transition-all duration-300 opacity-60 hover:opacity-100 shadow-xl"
          title="Click or move mouse to the top to reveal controls"
        >
          <Eye class="w-3.5 h-3.5 text-slate-400" />
          <span class="hidden sm:inline font-medium">Show Controls</span>
        </button>
      </template>

      <!-- Empty State When No Embed URLs Added -->
      <div v-else class="w-full h-full flex flex-col items-center justify-center p-8 text-center space-y-4">
        <div
          class="w-16 h-16 rounded-2xl bg-[#171a23] border border-slate-800 flex items-center justify-center text-slate-600 shadow-xl"
        >
          <Globe class="w-8 h-8 text-slate-500" />
        </div>
        <div class="space-y-1 max-w-md">
          <h3 class="text-base font-bold text-white">No Embed URLs Configured</h3>
          <p class="text-xs text-slate-400 leading-relaxed">
            Add your Grafana dashboards, OpenSearch Dashboards, Prometheus targets, or any monitoring web pages to view
            them live and auto-rotate in Slide Show.
          </p>
        </div>
        <button
          @click="openAddModal"
          class="px-4 py-2 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-xs font-bold inline-flex items-center gap-1.5"
        >
          <Plus class="w-4 h-4" />
          <span>Add Your First Embed URL</span>
        </button>
      </div>
    </div>

    <!-- ============================================================= -->
    <!-- TAB 2: MANAGE EMBED URLS TABLE -->
    <!-- ============================================================= -->
    <div v-if="activeTab === 'manage'" class="flex-1 p-6 overflow-y-auto max-w-6xl mx-auto w-full space-y-4">
      <div class="flex items-center justify-between">
        <div>
          <h2 class="text-sm font-bold text-white">Configured Embed URLs</h2>
          <p class="text-xs text-slate-400">List of web pages and dashboards for Slide Show rotation</p>
        </div>

        <button
          v-if="canManage"
          @click="openAddModal"
          class="flex items-center justify-center min-w-10 gap-1.5 px-3 py-1.5 rounded-lg text-xs font-bold bg-blue-600 hover:bg-blue-500 text-white shadow transition"
          aria-label="Add Embed URL"
        >
          <Plus class="w-3.5 h-3.5" />
          <span class="hidden sm:inline">Add Embed URL</span>
        </button>
      </div>

      <div class="bg-[#171a23] border border-slate-800 rounded-xl overflow-x-auto shadow-xl">
        <table class="w-full text-left text-xs font-sans">
          <thead
            class="bg-[#1c202b] text-slate-400 text-[10px] uppercase font-bold tracking-wider border-b border-slate-800"
          >
            <tr>
              <th class="p-3.5 w-12 text-center">Active</th>
              <th class="p-3.5">Name / Title</th>
              <th class="p-3.5">Embed URL Target</th>
              <th class="p-3.5 w-28">Rotation Interval</th>
              <th class="p-3.5 w-24">Zoom Scale</th>
              <th class="p-3.5 w-32 text-right">Actions</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-800/60 text-slate-300 text-xs">
            <tr v-for="item in embedList" :key="item.id" class="hover:bg-slate-800/30 transition">
              <td class="p-3.5 text-center">
                <button
                  @click="toggleItemActive(item)"
                  :class="[
                    item.isActive ? 'bg-emerald-500 text-white' : 'bg-slate-800 text-slate-500 border border-slate-700',
                    'w-5 h-5 rounded-md inline-flex items-center justify-center transition',
                  ]"
                  :title="item.isActive ? 'Active in Slide Show' : 'Paused'"
                >
                  <Check v-if="item.isActive" class="w-3.5 h-3.5" />
                  <X v-else class="w-3 h-3" />
                </button>
              </td>

              <td class="p-3.5 font-bold text-white flex items-center gap-2">
                <Globe class="w-4 h-4 text-slate-400 shrink-0" />
                <span>{{ item.name }}</span>
              </td>

              <td class="p-3.5 font-mono text-[11px] text-slate-400">
                <a
                  :href="item.url"
                  target="_blank"
                  class="hover:text-slate-200 hover:underline truncate block max-w-md"
                >
                  {{ item.url }}
                </a>
              </td>

              <td class="p-3.5 font-mono text-slate-300 font-bold">{{ item.interval }}s</td>

              <td class="p-3.5 font-mono text-slate-400">{{ item.zoom || 100 }}%</td>

              <td class="p-3.5 text-right space-x-1 whitespace-nowrap">
                <button
                  @click="openInNewTab(item.url)"
                  class="h-8 w-8 shrink-0 rounded bg-slate-800 hover:bg-slate-700 text-slate-300 transition inline-flex items-center justify-center"
                  title="Open in New Tab"
                >
                  <ExternalLink class="w-3.5 h-3.5" />
                </button>

                <button
                  v-if="canManage"
                  @click="openEditModal(item)"
                  class="h-8 w-8 shrink-0 rounded bg-slate-800 hover:bg-slate-700 text-slate-300 transition inline-flex items-center justify-center"
                  title="Edit URL"
                >
                  <Edit2 class="w-3.5 h-3.5" />
                </button>

                <button
                  v-if="canManage"
                  @click="deleteEmbed(item.id)"
                  class="h-8 w-8 shrink-0 rounded bg-slate-800 hover:bg-rose-900/40 text-slate-400 hover:text-rose-400 transition inline-flex items-center justify-center"
                  title="Delete"
                >
                  <Trash2 class="w-3.5 h-3.5" />
                </button>
              </td>
            </tr>

            <tr v-if="embedList.length === 0">
              <td colspan="6" class="p-12 text-center text-slate-500">
                No Embed URLs registered yet. Click "Add Embed URL" to add a dashboard link.
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- ============================================================= -->
    <!-- MODAL: ADD / EDIT EMBED URL -->
    <!-- ============================================================= -->
    <div
      v-if="isModalOpen"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/75 backdrop-blur-sm p-4 animate-in fade-in duration-150"
    >
      <div
        class="w-full max-w-lg bg-[#171a23] border border-slate-700 rounded-2xl p-6 shadow-2xl space-y-4 font-sans text-white"
      >
        <div class="flex items-center justify-between border-b border-slate-800 pb-3">
          <h3 class="text-sm font-bold flex items-center gap-2">
            <Globe class="w-4 h-4 text-slate-400" />
            <span>{{ editingId ? 'Edit Embed URL' : 'Add New Embed URL' }}</span>
          </h3>
          <button @click="isModalOpen = false" class="text-slate-400 hover:text-white">
            <X class="w-4 h-4" />
          </button>
        </div>

        <form @submit.prevent="saveEmbedUrl" class="space-y-4 text-xs">
          <div>
            <label class="block text-slate-400 mb-1 font-bold">Dashboard / URL Title</label>
            <input
              v-model="form.name"
              required
              placeholder="e.g. Grafana NOC Dashboard, OpenSearch Telemetry"
              class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-2 text-white focus:outline-none focus:border-brand-500"
            />
          </div>

          <div>
            <label class="block text-slate-400 mb-1 font-bold">Embed URL Link</label>
            <input
              v-model="form.url"
              required
              placeholder="http://10.20.30.40:3000/d/... or https://grafana.mycorp.com/..."
              class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-2 text-white font-mono focus:outline-none focus:border-brand-500"
            />
            <span class="text-[10px] text-slate-500 mt-1 block">
              Supports any iframe embeddable URL (Grafana, Kibana, OpenSearch, Prometheus, Uptime Kuma, Weathermap,
              etc.).
            </span>
            <!-- PNA warning in form if user inputs private IP while on public host -->
            <div
              v-if="isCurrentHostPublic && isPrivateIpOrHost(form.url)"
              class="mt-2 p-2.5 rounded-lg bg-amber-950/40 border border-amber-500/40 text-amber-200 text-xs flex items-start gap-2"
            >
              <AlertTriangle class="w-4 h-4 text-amber-400 shrink-0 mt-0.5" />
              <div class="space-y-1">
                <p class="font-bold text-amber-300">Private Network Access (PNA) Warning:</p>
                <p class="text-[11px] text-amber-200/90 leading-relaxed">
                  Hephaestus is accessed from a Public IP, while the embed URL uses a Local/Private IP ({{ form.url }}).
                  Chromium and Edge browsers block this iframe by default.
                </p>
                <button
                  type="button"
                  @click="showPnaHelpModal = true"
                  class="text-[11px] underline text-amber-300 hover:text-white font-semibold flex items-center gap-1"
                >
                  <HelpCircle class="w-3.5 h-3.5" />
                  <span>Learn how to resolve this (Disable browser flag in Edge/Chrome)</span>
                </button>
              </div>
            </div>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-slate-400 mb-1 font-bold">Rotation Interval (seconds)</label>
              <input
                v-model.number="form.interval"
                type="number"
                min="3"
                max="3600"
                required
                class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-2 text-white font-mono focus:outline-none focus:border-brand-500"
              />
              <span class="text-[10px] text-slate-500 mt-0.5 block">Time to display before rotating to next URL.</span>
            </div>

            <div>
              <label class="block text-slate-400 mb-1 font-bold">Zoom Scaling (%)</label>
              <select
                v-model.number="form.zoom"
                class="w-full bg-[#0f1219] border border-slate-700 rounded-lg px-3 py-2 text-white focus:outline-none focus:border-brand-500"
              >
                <option :value="100">100% (Default)</option>
                <option :value="90">90%</option>
                <option :value="80">80%</option>
                <option :value="75">75% (Dense NOC Grid)</option>
                <option :value="67">67%</option>
                <option :value="50">50%</option>
              </select>
            </div>
          </div>

          <div class="pt-2 border-t border-slate-800 flex items-center justify-between">
            <label class="flex items-center gap-2 cursor-pointer text-slate-300 text-xs">
              <input
                type="checkbox"
                v-model="form.isActive"
                class="rounded bg-slate-800 border-slate-700 text-blue-600 focus:ring-0"
              />
              <span>Include in Slide Show Auto-Rotation</span>
            </label>
          </div>

          <div class="flex justify-end gap-2 pt-2 border-t border-slate-800">
            <button type="button" @click="isModalOpen = false" class="px-3 py-2 text-slate-400 hover:text-white">
              Cancel
            </button>
            <button
              type="submit"
              class="px-4 py-2 bg-blue-600 hover:bg-blue-500 text-white font-bold rounded-lg shadow-lg"
            >
              Save Embed URL
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- ============================================================= -->
    <!-- MODAL: PRIVATE NETWORK ACCESS (PNA) HELP & GUIDE -->
    <!-- ============================================================= -->
    <div
      v-if="showPnaHelpModal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/80 backdrop-blur-md p-4 animate-in fade-in duration-150"
    >
      <div
        class="w-full max-w-2xl bg-[#171a23] border border-slate-700 rounded-2xl p-6 shadow-2xl space-y-4 font-sans text-white max-h-[90vh] overflow-y-auto"
      >
        <div class="flex items-center justify-between border-b border-slate-800 pb-3">
          <div class="flex items-center gap-2 text-rose-400">
            <AlertTriangle class="w-5 h-5" />
            <h3 class="text-base font-bold text-white">
              Browser Connection Blocked Resolution (Private Network Access)
            </h3>
          </div>
          <button
            @click="showPnaHelpModal = false"
            class="text-slate-400 hover:text-white h-8 w-8 shrink-0 rounded-lg hover:bg-slate-800 transition inline-flex items-center justify-center"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>

        <!-- Explanation of the error -->
        <div
          class="bg-rose-950/20 border border-rose-500/30 rounded-xl p-3.5 text-xs text-rose-200 leading-relaxed space-y-1"
        >
          <p class="font-bold text-rose-300">Why this error occurs:</p>
          <p class="text-slate-300">
            <em
              >"The connection is blocked because it was initiated by a public page to connect to devices or servers on
              your local network."</em
            >
          </p>
          <p class="text-slate-300 pt-1">
            Modern browsers (Google Chrome, Microsoft Edge, Brave) enforce
            <strong class="text-white">Private Network Access (PNA)</strong> security restrictions. If you open
            Hephaestus via a <strong class="text-amber-400">Public IP</strong>, the browser automatically blocks
            <code class="text-rose-300 bg-black/40 px-1 py-0.5 rounded">&lt;iframe&gt;</code> requests to
            <strong class="text-amber-400">Local/Private IPs</strong> (such as
            <code class="text-rose-300 bg-black/40 px-1 py-0.5 rounded">10.x.x.x</code> or
            <code class="text-rose-300 bg-black/40 px-1 py-0.5 rounded">192.168.x.x</code>).
          </p>
        </div>

        <!-- Solutions -->
        <div class="space-y-4 text-xs">
          <!-- Solution 1: Disable Browser Flag (Recommended & Fastest) -->
          <div class="bg-[#0f1219] border border-blue-500/30 rounded-xl p-4 space-y-3">
            <div class="flex items-center gap-2">
              <span
                class="w-6 h-6 rounded-full bg-blue-600 text-white font-bold flex items-center justify-center text-xs"
                >1</span
              >
              <h4 class="font-bold text-sm text-blue-300">Fastest Solution (1 Minute): Disable Browser Flag</h4>
              <span
                class="px-2 py-0.5 rounded bg-emerald-500/20 text-emerald-300 text-[10px] font-bold border border-emerald-500/30"
                >Recommended</span
              >
            </div>

            <p class="text-slate-300 leading-relaxed">
              Simply disable PNA protection in the browser used to display the Slideshow / NOC Dashboard:
            </p>

            <!-- Microsoft Edge -->
            <div class="bg-[#171a23] border border-slate-800 rounded-lg p-3 space-y-2">
              <div class="flex items-center justify-between">
                <span class="font-bold text-white flex items-center gap-1.5">
                  <Globe class="w-4 h-4 text-slate-400" />
                  <span>For Microsoft Edge:</span>
                </span>
                <button
                  @click="copyFlagUrl('edge://flags/#block-insecure-private-network-requests')"
                  class="px-2 h-8 rounded bg-slate-800 hover:bg-slate-700 text-[11px] text-slate-300 flex items-center gap-1 transition"
                >
                  <Copy class="w-3 h-3" />
                  <span>{{
                    copiedFlag === 'edge://flags/#block-insecure-private-network-requests' ? 'Copied!' : 'Copy Flag URL'
                  }}</span>
                </button>
              </div>
              <div class="font-mono text-[11px] bg-black/50 p-2 rounded text-slate-300 select-all">
                edge://flags/#block-insecure-private-network-requests
              </div>
              <ol class="list-decimal list-inside space-y-1 text-slate-300 text-[11px] pl-1">
                <li>Open a new tab in Edge, paste the flag URL above, and press <strong>Enter</strong>.</li>
                <li>
                  Change <strong class="text-slate-200">Block insecure private network requests</strong> from
                  <em>Default</em> to <strong class="text-emerald-400">Disabled</strong>.
                </li>
                <li>
                  Click the <strong class="text-white">Restart / Relaunch</strong> button at the bottom right of the
                  browser.
                </li>
              </ol>
            </div>

            <!-- Google Chrome -->
            <div class="bg-[#171a23] border border-slate-800 rounded-lg p-3 space-y-2">
              <div class="flex items-center justify-between">
                <span class="font-bold text-white flex items-center gap-1.5">
                  <Globe class="w-4 h-4 text-slate-400" />
                  <span>For Google Chrome:</span>
                </span>
                <button
                  @click="copyFlagUrl('chrome://flags/#block-insecure-private-network-requests')"
                  class="px-2 h-8 rounded bg-slate-800 hover:bg-slate-700 text-[11px] text-slate-300 flex items-center gap-1 transition"
                >
                  <Copy class="w-3 h-3" />
                  <span>{{
                    copiedFlag === 'chrome://flags/#block-insecure-private-network-requests'
                      ? 'Copied!'
                      : 'Copy Flag URL'
                  }}</span>
                </button>
              </div>
              <div class="font-mono text-[11px] bg-black/50 p-2 rounded text-slate-300 select-all">
                chrome://flags/#block-insecure-private-network-requests
              </div>
              <ol class="list-decimal list-inside space-y-1 text-slate-300 text-[11px] pl-1">
                <li>Open a new tab in Chrome, paste the flag URL above, and press <strong>Enter</strong>.</li>
                <li>
                  Change <strong class="text-amber-300">Block insecure private network requests</strong> to
                  <strong class="text-emerald-400">Disabled</strong>.
                </li>
                <li>Click the <strong class="text-blue-400">Relaunch</strong> button in the browser.</li>
              </ol>
            </div>
          </div>

          <!-- Solution 2: Access via Local IP / VPN -->
          <div class="bg-[#0f1219] border border-slate-800 rounded-xl p-4 space-y-2">
            <div class="flex items-center gap-2">
              <span
                class="w-6 h-6 rounded-full bg-slate-700 text-white font-bold flex items-center justify-center text-xs"
                >2</span
              >
              <h4 class="font-bold text-sm text-slate-200">Solution 2: Access Hephaestus via Local IP / VPN</h4>
            </div>
            <p class="text-slate-300 leading-relaxed">
              If your computer is on the same LAN or connected via VPN to the server, open Hephaestus using its Local IP
              (e.g. <code class="text-emerald-300">http://10.20.x.x:8282/slideshow</code>) instead of a Public IP.
              Because both destinations reside on a private network, the browser will not block embedded iframes.
            </p>
          </div>

          <!-- Solution 3: Reverse Proxy or Public Domain -->
          <div class="bg-[#0f1219] border border-slate-800 rounded-xl p-4 space-y-2">
            <div class="flex items-center gap-2">
              <span
                class="w-6 h-6 rounded-full bg-slate-700 text-white font-bold flex items-center justify-center text-xs"
                >3</span
              >
              <h4 class="font-bold text-sm text-slate-200">Solution 3: Configure Reverse Proxy in Hephaestus Nginx</h4>
            </div>
            <p class="text-slate-300 leading-relaxed">
              Create a reverse proxy route in Hephaestus Nginx pointing to Grafana (<code class="text-blue-300"
                >http://103.235.72.45:8282/grafana/</code
              >). This places both endpoints on the same origin (Same-Origin), bypassing PNA restrictions.
            </p>
          </div>

          <!-- Grafana Configuration Notice -->
          <div class="bg-slate-900/60 border border-slate-800 rounded-xl p-3.5 space-y-1.5 text-[11px] text-slate-400">
            <p class="font-bold text-slate-300">Grafana Dashboard Embedding Notice:</p>
            <p>
              Ensure the following settings are enabled in your Grafana server's
              <code class="text-amber-300">/etc/grafana/grafana.ini</code>:
            </p>
            <div class="bg-black/50 font-mono text-[10px] text-slate-300 p-2 rounded">
              [security]<br />
              allow_embedding = true<br />
              cookie_samesite = none
            </div>
          </div>
        </div>

        <div class="flex justify-end pt-2 border-t border-slate-800">
          <button
            @click="showPnaHelpModal = false"
            class="px-4 py-2 bg-blue-600 hover:bg-blue-500 text-white font-bold rounded-lg text-xs transition"
          >
            Understood & Close
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { Trash2, RefreshCw, TriangleAlert } from 'lucide-vue-next';

// One confirmation surface for the whole panel: every destructive or
// irreversible action looks the same and no view falls back to window.confirm.
const props = withDefaults(
  defineProps<{
    open: boolean;
    title: string;
    confirmLabel?: string;
    busyLabel?: string;
    cancelLabel?: string;
    busy?: boolean;
    tone?: 'danger' | 'warning';
  }>(),
  {
    confirmLabel: 'Confirm Delete',
    busyLabel: 'Working…',
    cancelLabel: 'Cancel',
    busy: false,
    tone: 'danger',
  },
);

const emit = defineEmits<{ (e: 'confirm'): void; (e: 'cancel'): void }>();

const icon = computed(() => (props.tone === 'warning' ? TriangleAlert : Trash2));
const iconClass = computed(() =>
  props.tone === 'warning' ? 'bg-amber-500/10 text-amber-500' : 'bg-rose-500/10 text-rose-500',
);
const confirmClass = computed(() =>
  props.tone === 'warning' ? 'bg-amber-600 hover:bg-amber-500 text-white' : 'bg-rose-600 hover:bg-rose-500 text-white',
);

const cancel = () => {
  if (!props.busy) emit('cancel');
};
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-900/60 dark:bg-black/80 backdrop-blur-sm animate-in fade-in"
    @click.self="cancel"
  >
    <div
      class="bg-white dark:bg-[#111624] border border-slate-200 dark:border-[#1f283d] rounded-2xl w-full max-w-sm shadow-2xl p-5 space-y-4 text-center"
      role="dialog"
      aria-modal="true"
    >
      <div class="w-12 h-12 rounded-full flex items-center justify-center mx-auto" :class="iconClass">
        <component :is="icon" class="w-6 h-6" />
      </div>
      <div class="space-y-1">
        <h3 class="text-sm font-bold text-slate-900 dark:text-white">{{ title }}</h3>
        <p class="text-xs text-slate-500 dark:text-slate-400">
          <slot />
        </p>
      </div>
      <div class="flex items-center justify-center gap-2 pt-2">
        <button
          type="button"
          :disabled="busy"
          @click="cancel"
          class="px-3 py-1.5 text-xs text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white cursor-pointer disabled:opacity-50"
        >
          {{ cancelLabel }}
        </button>
        <button
          type="button"
          :disabled="busy"
          @click="emit('confirm')"
          class="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-xs font-bold transition cursor-pointer disabled:opacity-50"
          :class="confirmClass"
        >
          <RefreshCw v-if="busy" class="w-3.5 h-3.5 animate-spin" />
          {{ busy ? busyLabel : confirmLabel }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { Check, AlertCircle } from 'lucide-vue-next';

// The one toast shape: a fixed top-right banner that a view shows after a save,
// delete or failed action.
withDefaults(defineProps<{ text: string; type?: 'success' | 'error' }>(), { type: 'success' });
</script>

<template>
  <div
    class="fixed top-5 right-5 z-[9999] flex items-center gap-2.5 px-4 py-3 rounded-xl shadow-2xl text-xs font-semibold border pointer-events-auto"
    :class="
      type === 'success'
        ? 'bg-emerald-50 dark:bg-[#0a2318] border-emerald-500/40 text-emerald-800 dark:text-emerald-300 shadow-emerald-950/10'
        : 'bg-rose-50 dark:bg-[#250d12] border-rose-500/40 text-rose-800 dark:text-rose-300 shadow-rose-950/10'
    "
    role="status"
  >
    <Check v-if="type === 'success'" class="w-4 h-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
    <AlertCircle v-else class="w-4 h-4 shrink-0 text-rose-600 dark:text-rose-400" />
    <span>{{ text }}</span>
  </div>
</template>

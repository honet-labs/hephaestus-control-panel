<script setup lang="ts">
// Empty state for a list or table that has nothing to show yet. Views pass the
// reason in the default slot and an optional call to action in `action`.
withDefaults(defineProps<{ title: string; compact?: boolean }>(), { compact: false });
</script>

<template>
  <div
    class="text-center space-y-3"
    :class="
      compact
        ? 'p-6'
        : 'p-12 bg-white dark:bg-[#1b1e26] border border-slate-200 dark:border-slate-800/80 rounded-xl shadow-sm'
    "
  >
    <div
      v-if="$slots.icon"
      class="w-12 h-12 rounded-full bg-slate-100 dark:bg-slate-800 text-slate-500 dark:text-slate-400 flex items-center justify-center mx-auto"
    >
      <slot name="icon" />
    </div>
    <h3 class="text-sm font-bold text-slate-900 dark:text-white">{{ title }}</h3>
    <p v-if="$slots.default" class="text-xs text-slate-500 dark:text-slate-400 max-w-sm mx-auto">
      <slot />
    </p>
    <div v-if="$slots.action" class="pt-1">
      <slot name="action" />
    </div>
  </div>
</template>

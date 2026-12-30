<script setup lang="ts">
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { ChevronRight } from 'lucide-vue-next';

interface Crumb {
  label: string;
  to?: string;
}

const props = defineProps<{ page: string }>();
const route = useRoute();

// Group is derived from the same path prefixes the sidebar uses; only groups
// that have a real route are linked.
const groups: { label: string; to?: string; match: RegExp }[] = [
  { label: 'Infrastructure', match: /^\/(inventory|infrastructure|remote-)/ },
  {
    label: 'App Services',
    to: '/app-services',
    match: /^\/(haproxy-config|wireguard-vpn|opensearch-cluster|dataprepper-config|prometheus-config|opentelemetry-)/,
  },
  { label: 'Networking', match: /^\/(network-topology|ipam)/ },
  { label: 'Tools', match: /^\/(snmp|grok-debugger|backup)/ },
  { label: 'Security', match: /^\/security/ },
  { label: 'Monitoring', match: /^\/(events|monitoring|status-pages|slideshow)/ },
  { label: 'Report', match: /^\/(reports|report)/ },
  { label: 'Settings', to: '/settings', match: /^\/settings/ },
];

const isDashboard = computed(() => route.path === '/');

const items = computed<Crumb[]>(() => {
  if (isDashboard.value) return [{ label: props.page }];
  const list: Crumb[] = [];
  const group = groups.find((g) => g.match.test(route.path));
  if (group && !props.page.toLowerCase().startsWith(group.label.toLowerCase())) {
    list.push({ label: group.label, to: group.to });
  }
  list.push({ label: props.page });
  return list;
});
</script>

<template>
  <nav aria-label="Breadcrumb" class="flex min-w-0 items-center gap-1.5 text-xs">
    <router-link
      v-if="!isDashboard"
      to="/"
      class="shrink-0 font-medium text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white"
      >Overview</router-link
    >
    <template v-for="(item, i) in items" :key="i">
      <ChevronRight
        v-if="!isDashboard || i > 0"
        class="w-3 h-3 shrink-0 text-slate-300 dark:text-slate-600"
        aria-hidden="true"
      />
      <router-link
        v-if="item.to && i < items.length - 1"
        :to="item.to"
        class="shrink-0 font-medium text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white"
        >{{ item.label }}</router-link
      >
      <span
        v-else
        class="truncate"
        :class="
          i === items.length - 1
            ? 'font-semibold text-slate-900 dark:text-white'
            : 'font-medium text-slate-500 dark:text-slate-400'
        "
        :aria-current="i === items.length - 1 ? 'page' : undefined"
        >{{ item.label }}</span
      >
    </template>
  </nav>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import axios from '@/lib/api';
import { ShieldCheck, AlertTriangle, Loader2 } from 'lucide-vue-next';
import ThemeToggle from '../components/ThemeToggle.vue';

const route = useRoute();
const router = useRouter();
const status = ref<'loading' | 'success' | 'error'>('loading');
const message = ref('');

onMounted(async () => {
  const token = typeof route.query.token === 'string' ? route.query.token : '';
  if (!token) {
    status.value = 'error';
    message.value = 'Verification token is missing from the link.';
    return;
  }
  try {
    const res = await axios.post('/api/v1/auth/verify-email', { token });
    status.value = 'success';
    message.value = res.data?.message || 'Email verified successfully.';
  } catch (err: any) {
    status.value = 'error';
    message.value = err.response?.data?.error || 'Verification link is invalid or expired.';
  }
});
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-slate-100 dark:bg-[#090d16] p-4 font-sans relative">
    <div class="absolute top-4 right-4">
      <ThemeToggle variant="compact" />
    </div>

    <div class="w-full max-w-sm space-y-6">
      <div class="text-center space-y-2">
        <div
          class="w-14 h-14 rounded-2xl bg-gradient-to-tr from-[#293681] to-[#4274D9] mx-auto flex items-center justify-center shadow-xl shadow-[#4274D9]/30 font-mono font-black text-sm text-white tracking-tight"
        >
          HCP
        </div>
        <h1 class="text-xl font-bold text-slate-900 dark:text-white tracking-tight">HEPHAESTUS</h1>
        <p class="text-xs text-slate-500 dark:text-[#95CCDD] font-medium">Email Verification</p>
      </div>

      <div
        class="p-6 bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] rounded-2xl shadow-xl dark:shadow-2xl space-y-4 text-center"
      >
        <template v-if="status === 'loading'">
          <Loader2 class="w-8 h-8 mx-auto text-slate-400 animate-spin" />
          <p class="text-xs text-slate-500 dark:text-slate-400">Verifying your email address...</p>
        </template>
        <template v-else-if="status === 'success'">
          <div
            class="w-12 h-12 rounded-full bg-emerald-500/10 text-emerald-500 flex items-center justify-center mx-auto"
          >
            <ShieldCheck class="w-6 h-6" />
          </div>
          <p class="text-sm font-bold text-slate-900 dark:text-white">Email verified</p>
          <p class="text-xs text-slate-500 dark:text-slate-400">{{ message }}</p>
        </template>
        <template v-else>
          <div class="w-12 h-12 rounded-full bg-rose-500/10 text-rose-500 flex items-center justify-center mx-auto">
            <AlertTriangle class="w-6 h-6" />
          </div>
          <p class="text-sm font-bold text-slate-900 dark:text-white">Verification failed</p>
          <p class="text-xs text-slate-500 dark:text-slate-400">{{ message }}</p>
        </template>

        <button
          @click="router.push('/login')"
          class="w-full py-2.5 bg-blue-600 hover:bg-blue-500 text-white font-bold rounded-lg text-xs transition cursor-pointer"
        >
          Go to Sign In
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { useRouter } from 'vue-router';
import axios from '@/lib/api';
import { useAuthStore } from '../stores/auth';
import { AlertCircle } from 'lucide-vue-next';
import ThemeToggle from '../components/ThemeToggle.vue';

const username = ref('admin');
const password = ref('');
const confirmPassword = ref('');
const error = ref('');
const loading = ref(false);
const router = useRouter();
const authStore = useAuthStore();

const handleSetup = async () => {
  if (password.value !== confirmPassword.value) {
    error.value = 'Passwords do not match';
    return;
  }
  if (password.value.length < 10) {
    error.value = 'Password must be at least 10 characters';
    return;
  }

  error.value = '';
  loading.value = true;
  try {
    const res = await axios.post('/api/v1/setup/complete', {
      username: username.value,
      password: password.value,
    });
    if (res.data.success) {
      authStore.setAuth(res.data.data.user);
      router.push('/');
    }
  } catch (err: any) {
    error.value = err.response?.data?.error || 'Setup failed';
  } finally {
    loading.value = false;
  }
};
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-slate-100 dark:bg-[#090d16] p-4 font-sans relative">
    <div class="absolute top-4 right-4">
      <ThemeToggle variant="compact" />
    </div>

    <div class="w-full max-w-md space-y-6">
      <div class="text-center space-y-2">
        <div
          class="w-14 h-14 rounded-2xl bg-gradient-to-tr from-[#293681] to-[#4274D9] mx-auto flex items-center justify-center shadow-xl shadow-[#4274D9]/30 font-mono font-black text-sm text-white tracking-tight"
        >
          HCP
        </div>
        <h1 class="text-xl font-bold text-slate-900 dark:text-white tracking-tight">Hephaestus Control Panel (HCP)</h1>
        <p class="text-xs text-slate-500 dark:text-slate-400">
          Initialize your master administrator account to get started
        </p>
      </div>

      <div
        class="p-6 bg-white dark:bg-[#0e121c] border border-slate-200 dark:border-[#1b2234] rounded-2xl shadow-xl dark:shadow-2xl space-y-4"
      >
        <div
          v-if="error"
          class="p-3 rounded-lg bg-rose-500/10 border border-rose-500/20 text-rose-600 dark:text-rose-400 text-xs flex items-center gap-2"
        >
          <AlertCircle class="w-4 h-4 shrink-0" />
          <span>{{ error }}</span>
        </div>

        <form
          id="setup-form"
          @submit.prevent="handleSetup"
          method="post"
          action="/api/v1/setup/complete"
          class="space-y-4 text-xs"
        >
          <div>
            <label for="setup-username" class="block text-slate-600 dark:text-slate-400 mb-1 font-medium"
              >Administrator Username</label
            >
            <input
              id="setup-username"
              name="username"
              autocomplete="username"
              autocapitalize="none"
              spellcheck="false"
              v-model="username"
              required
              class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 focus:outline-none focus:border-[#4274D9] transition"
            />
          </div>

          <div>
            <label for="setup-password" class="block text-slate-600 dark:text-slate-400 mb-1 font-medium"
              >Password</label
            >
            <input
              id="setup-password"
              name="password"
              autocomplete="new-password"
              v-model="password"
              type="password"
              required
              class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 focus:outline-none focus:border-[#4274D9] transition"
              placeholder="Minimum 10 characters"
            />
          </div>

          <div>
            <label for="setup-confirm-password" class="block text-slate-600 dark:text-slate-400 mb-1 font-medium"
              >Confirm Password</label
            >
            <input
              id="setup-confirm-password"
              name="confirm-password"
              autocomplete="new-password"
              v-model="confirmPassword"
              type="password"
              required
              class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg px-3 py-2 text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 focus:outline-none focus:border-[#4274D9] transition"
              placeholder="Re-enter password"
            />
          </div>

          <button
            id="setup-submit-btn"
            type="submit"
            :disabled="loading"
            class="w-full py-2.5 bg-[#4274D9] hover:bg-[#3461c2] disabled:opacity-50 text-white font-bold rounded-lg shadow-lg shadow-[#4274D9]/25 transition duration-150 cursor-pointer"
          >
            {{ loading ? 'Initializing...' : 'Complete Installation' }}
          </button>
        </form>
      </div>
    </div>
  </div>
</template>

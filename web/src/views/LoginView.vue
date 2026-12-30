<script setup lang="ts">
import { ref, onMounted } from 'vue';
import { useRouter, useRoute } from 'vue-router';
import axios from '@/lib/api';
import { useAuthStore } from '../stores/auth';
import { ShieldCheck, Lock, User, AlertCircle } from 'lucide-vue-next';
import ThemeToggle from '../components/ThemeToggle.vue';

const username = ref('');
const password = ref('');
const mfaCode = ref('');
const mfaRequired = ref(false);
const neverExpire = ref(true);
const error = ref('');
const loading = ref(false);
const router = useRouter();
const route = useRoute();
const authStore = useAuthStore();

const checkSetup = async () => {
  try {
    const res = await axios.get('/api/v1/setup/status');
    if (res.data.success && !res.data.data.setupCompleted) {
      router.push('/setup');
    }
  } catch (_) {}
};

const handleLogin = async () => {
  error.value = '';
  loading.value = true;
  try {
    const res = await axios.post('/api/v1/auth/login', {
      username: username.value,
      password: password.value,
      mfaCode: mfaRequired.value ? mfaCode.value.trim() : '',
      neverExpire: neverExpire.value,
    });
    if (res.data.success) {
      authStore.setAuth(res.data.data.user);
      const redirectTarget = (route.query.redirect as string) || '/';
      router.push(redirectTarget);
    }
  } catch (err: any) {
    if (err.response?.status === 422 && err.response?.data?.error === 'MFA_REQUIRED') {
      mfaRequired.value = true;
      mfaCode.value = '';
      error.value = '';
    } else {
      error.value = err.response?.data?.message || 'Login failed. Please check credentials.';
    }
  } finally {
    loading.value = false;
  }
};

onMounted(() => {
  checkSetup();
});
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-slate-100 dark:bg-[#090d16] p-4 font-sans relative">
    <div class="absolute top-4 right-4">
      <ThemeToggle variant="compact" />
    </div>

    <div class="w-full max-w-sm space-y-6">
      <!-- Logo Brand -->
      <div class="text-center space-y-2">
        <div
          class="w-14 h-14 rounded-2xl bg-gradient-to-tr from-[#293681] to-[#4274D9] mx-auto flex items-center justify-center shadow-xl shadow-[#4274D9]/30 font-mono font-black text-sm text-white tracking-tight"
        >
          HCP
        </div>
        <h1 class="text-xl font-bold text-slate-900 dark:text-white tracking-tight">HEPHAESTUS</h1>
        <p class="text-xs text-slate-500 dark:text-[#95CCDD] font-medium">Control Panel (HCP) — Sign In</p>
      </div>

      <!-- Login Form Card -->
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
          id="login-form"
          @submit.prevent="handleLogin"
          method="post"
          action="/api/v1/auth/login"
          class="space-y-4 text-xs"
        >
          <div>
            <label for="login-username" class="block text-slate-600 dark:text-slate-400 mb-1 font-medium"
              >Username</label
            >
            <div class="relative">
              <User class="w-4 h-4 absolute left-3 top-2.5 text-slate-400 dark:text-[#95CCDD]" />
              <input
                id="login-username"
                name="username"
                autocomplete="username"
                autocapitalize="none"
                spellcheck="false"
                v-model="username"
                type="text"
                required
                class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg pl-9 pr-3 py-2 text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 focus:outline-none focus:border-[#4274D9] transition"
                placeholder="admin"
              />
            </div>
          </div>

          <div>
            <label for="login-password" class="block text-slate-600 dark:text-slate-400 mb-1 font-medium"
              >Password</label
            >
            <div class="relative">
              <Lock class="w-4 h-4 absolute left-3 top-2.5 text-slate-400 dark:text-[#95CCDD]" />
              <input
                id="login-password"
                name="password"
                autocomplete="current-password"
                v-model="password"
                type="password"
                required
                class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg pl-9 pr-3 py-2 text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 focus:outline-none focus:border-[#4274D9] transition"
                placeholder="••••••••"
              />
            </div>
          </div>

          <div v-if="mfaRequired">
            <label for="login-mfa" class="block text-slate-600 dark:text-slate-400 mb-1 font-medium"
              >Authenticator Code (MFA)</label
            >
            <div class="relative">
              <ShieldCheck class="w-4 h-4 absolute left-3 top-2.5 text-slate-400 dark:text-[#95CCDD]" />
              <input
                id="login-mfa"
                name="mfaCode"
                autocomplete="one-time-code"
                inputmode="numeric"
                maxlength="6"
                v-model="mfaCode"
                type="text"
                required
                class="w-full bg-slate-50 dark:bg-[#141824] border border-slate-300 dark:border-[#1b2234] rounded-lg pl-9 pr-3 py-2 text-slate-900 dark:text-white placeholder-slate-400 dark:placeholder-slate-500 font-mono tracking-widest focus:outline-none focus:border-[#4274D9] transition"
                placeholder="123456"
              />
            </div>
            <p class="text-[10px] text-slate-500 dark:text-slate-400 mt-1">
              Enter the 6-digit code from your authenticator app.
            </p>
          </div>

          <!-- Never Expire Session Option -->
          <div class="flex items-center justify-between pt-0.5">
            <label
              class="flex items-center gap-2 cursor-pointer select-none text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-300"
            >
              <input
                id="login-never-expire"
                type="checkbox"
                v-model="neverExpire"
                class="w-3.5 h-3.5 rounded border-slate-300 dark:border-[#1b2234] bg-white dark:bg-[#141824] text-[#4274D9] focus:ring-0 focus:ring-offset-0 cursor-pointer accent-[#4274D9]"
              />
              <span class="text-[11px]">Stay signed in (Never expire session)</span>
            </label>
          </div>

          <button
            id="login-submit-btn"
            type="submit"
            :disabled="loading"
            class="w-full py-2.5 bg-[#4274D9] hover:bg-[#3461c2] disabled:opacity-50 text-white font-bold rounded-lg shadow-lg shadow-[#4274D9]/25 transition duration-150 cursor-pointer"
          >
            {{ loading ? 'Signing In...' : mfaRequired ? 'Verify & Sign In' : 'Sign In' }}
          </button>
        </form>
      </div>

      <div class="text-center">
        <p
          class="text-[11px] text-slate-500 dark:text-[#95CCDD]/70 flex items-center justify-center gap-1.5 font-medium"
        >
          <ShieldCheck class="w-3.5 h-3.5 text-[#4274D9]" />
          Protected by HCP End-to-End Vault Authentication
        </p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { useI18n } from '../composables/useI18n'

const router = useRouter()
const auth = useAuthStore()
const { t } = useI18n()
const username = ref('')
const password = ref('')
const totp = ref('')
const needTotp = ref(false)
const error = ref('')
const loading = ref(false)

async function submit() {
  error.value = ''
  loading.value = true
  try {
    await auth.login(username.value, password.value, totp.value)
    router.push('/')
  } catch (e: any) {
    if (e.totpRequired) {
      needTotp.value = true
      error.value = ''
    } else if (e.status === 429) {
      error.value = t('login.locked')
    } else {
      error.value = t('login.invalid')
    }
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-slate-900">
    <div class="w-full max-w-sm bg-slate-800 rounded-lg border border-slate-700 p-8">
      <h1 class="text-2xl font-bold text-cyan-400 mb-6 text-center">{{ t('login.title') }}</h1>
      <form @submit.prevent="submit" class="space-y-4">
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('login.username') }}</label>
          <input
            v-model="username"
            type="text"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            autocomplete="username"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('login.password') }}</label>
          <input
            v-model="password"
            type="password"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            autocomplete="current-password"
          />
        </div>
        <div v-if="needTotp">
          <label class="block text-xs text-slate-400 mb-1">{{ t('login.totp') }}</label>
          <input
            v-model="totp"
            type="text"
            inputmode="numeric"
            maxlength="6"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            autocomplete="one-time-code"
          />
        </div>
        <p v-if="error" class="text-red-400 text-xs">{{ error }}</p>
        <button
          type="submit"
          :disabled="loading"
          class="w-full py-2 rounded bg-cyan-600 text-white text-sm font-medium hover:bg-cyan-500 disabled:opacity-50 transition-colors"
        >
          {{ loading ? t('login.signing_in') : t('login.signin') }}
        </button>
      </form>
    </div>
  </div>
</template>
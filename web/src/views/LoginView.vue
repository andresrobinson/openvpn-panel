<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'

const router = useRouter()
const auth = useAuthStore()
const username = ref('')
const password = ref('')
const error = ref('')
const loading = ref(false)

async function submit() {
  error.value = ''
  loading.value = true
  try {
    await auth.login(username.value, password.value)
    router.push('/')
  } catch (e: any) {
    error.value = 'Invalid credentials'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="min-h-screen flex items-center justify-center bg-slate-900">
    <div class="w-full max-w-sm bg-slate-800 rounded-lg border border-slate-700 p-8">
      <h1 class="text-2xl font-bold text-cyan-400 mb-6 text-center">OVPN Panel</h1>
      <form @submit.prevent="submit" class="space-y-4">
        <div>
          <label class="block text-xs text-slate-400 mb-1">Username</label>
          <input
            v-model="username"
            type="text"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            autocomplete="username"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">Password</label>
          <input
            v-model="password"
            type="password"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            autocomplete="current-password"
          />
        </div>
        <p v-if="error" class="text-red-400 text-xs">{{ error }}</p>
        <button
          type="submit"
          :disabled="loading"
          class="w-full py-2 rounded bg-cyan-600 text-white text-sm font-medium hover:bg-cyan-500 disabled:opacity-50 transition-colors"
        >
          {{ loading ? 'Signing in...' : 'Sign In' }}
        </button>
      </form>
    </div>
  </div>
</template>
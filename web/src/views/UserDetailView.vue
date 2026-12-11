<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'
import { useSetupStore } from '../stores/setup'

const route = useRoute()
const { get, loading } = useApi()
const { t } = useI18n()
const setup = useSetupStore()
const user = ref<any>(null)
const certs = ref<any[]>([])

onMounted(async () => {
  try {
    const data = await get(`/vpn/users/${route.params.id}`)
    user.value = data.user
    certs.value = data.certificates
  } catch {}
})

async function downloadOvpn() {
  if (!user.value) return
  const token = localStorage.getItem('token')
  try {
    const res = await fetch(`/api/vpn/users/${user.value.id}/download`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    if (!res.ok) throw new Error('download failed')
    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `${user.value.common_name}.ovpn`
    a.click()
    URL.revokeObjectURL(url)
  } catch {}
}
</script>

<template>
  <div>
    <router-link to="/users" class="text-sm text-cyan-400 hover:underline mb-4 inline-block">&larr; {{ t('user.back') }}</router-link>

    <div v-if="loading" class="text-slate-400">{{ t('user.loading') }}</div>

    <template v-if="user">
      <div class="flex items-center justify-between mb-6">
        <h1 class="text-xl font-bold">{{ user.common_name }}</h1>
        <button
          v-if="setup.pkiCanSign"
          @click="downloadOvpn"
          class="px-3 py-1.5 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 transition-colors"
        >
          {{ t('user.download_ovpn') }}
        </button>
      </div>

      <div class="grid grid-cols-2 gap-4 mb-6">
        <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
          <div class="text-xs text-slate-400">{{ t('user.username') }}</div>
          <div class="text-white">{{ user.username || '-' }}</div>
        </div>
        <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
          <div class="text-xs text-slate-400">{{ t('user.email') }}</div>
          <div class="text-white">{{ user.email || '-' }}</div>
        </div>
        <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
          <div class="text-xs text-slate-400">{{ t('user.created') }}</div>
          <div class="text-white text-sm">{{ user.created_at }}</div>
        </div>
        <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
          <div class="text-xs text-slate-400">{{ t('user.status') }}</div>
          <div class="text-white">
            <span
              class="px-2 py-0.5 rounded text-xs"
              :class="user.enabled ? 'bg-green-900 text-green-300' : 'bg-red-900 text-red-300'"
            >
              {{ user.enabled ? t('user.active') : t('user.disabled') }}
            </span>
          </div>
        </div>
      </div>

      <h2 class="text-lg font-semibold mb-3">{{ t('user.certificates') }}</h2>
      <div class="bg-slate-800 rounded-lg border border-slate-700 overflow-hidden">
        <table class="w-full text-sm">
          <thead class="bg-slate-900">
            <tr>
              <th class="text-left px-4 py-3 text-slate-400">{{ t('user.serial') }}</th>
              <th class="text-left px-4 py-3 text-slate-400">{{ t('user.type') }}</th>
              <th class="text-left px-4 py-3 text-slate-400">{{ t('user.status') }}</th>
              <th class="text-left px-4 py-3 text-slate-400">{{ t('user.expires') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="c in certs" :key="c.id" class="border-t border-slate-700">
              <td class="px-4 py-3 font-mono text-xs text-slate-300">{{ c.serial_hex }}</td>
              <td class="px-4 py-3 text-slate-300">{{ c.type }}</td>
              <td class="px-4 py-3">
                <span
                  class="px-2 py-0.5 rounded text-xs"
                  :class="c.status === 'valid' ? 'bg-green-900 text-green-300' : c.status === 'revoked' ? 'bg-red-900 text-red-300' : 'bg-yellow-900 text-yellow-300'"
                >
                  {{ c.status }}
                </span>
              </td>
              <td class="px-4 py-3 text-slate-400 text-xs">{{ c.expires_at }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </div>
</template>
<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '../composables/useApi'

const route = useRoute()
const { get, loading } = useApi()
const user = ref<any>(null)
const certs = ref<any[]>([])

onMounted(async () => {
  const data = await get(`/vpn/users/${route.params.id}`)
  user.value = data.user
  certs.value = data.certificates
})
</script>

<template>
  <div>
    <router-link to="/users" class="text-sm text-cyan-400 hover:underline mb-4 inline-block">&larr; Back to Users</router-link>

    <div v-if="loading" class="text-slate-400">Loading...</div>

    <template v-if="user">
      <h1 class="text-xl font-bold mb-6">{{ user.common_name }}</h1>

      <div class="grid grid-cols-2 gap-4 mb-6">
        <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
          <div class="text-xs text-slate-400">Username</div>
          <div class="text-white">{{ user.username || '-' }}</div>
        </div>
        <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
          <div class="text-xs text-slate-400">Email</div>
          <div class="text-white">{{ user.email || '-' }}</div>
        </div>
        <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
          <div class="text-xs text-slate-400">Created</div>
          <div class="text-white text-sm">{{ user.created_at }}</div>
        </div>
        <div class="bg-slate-800 rounded-lg border border-slate-700 p-4">
          <div class="text-xs text-slate-400">Status</div>
          <div class="text-white">
            <span
              class="px-2 py-0.5 rounded text-xs"
              :class="user.enabled ? 'bg-green-900 text-green-300' : 'bg-red-900 text-red-300'"
            >
              {{ user.enabled ? 'Active' : 'Disabled' }}
            </span>
          </div>
        </div>
      </div>

      <h2 class="text-lg font-semibold mb-3">Certificates</h2>
      <div class="bg-slate-800 rounded-lg border border-slate-700 overflow-hidden">
        <table class="w-full text-sm">
          <thead class="bg-slate-900">
            <tr>
              <th class="text-left px-4 py-3 text-slate-400">Serial</th>
              <th class="text-left px-4 py-3 text-slate-400">Type</th>
              <th class="text-left px-4 py-3 text-slate-400">Status</th>
              <th class="text-left px-4 py-3 text-slate-400">Expires</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="c in certs" :key="c.id" class="border-t border-slate-700">
              <td class="px-4 py-3 font-mono text-xs text-slate-300">{{ c.serial_hex }}</td>
              <td class="px-4 py-3 text-slate-300">{{ c.type }}</td>
              <td class="px-4 py-3">
                <span
                  class="px-2 py-0.5 rounded text-xs"
                  :class="{
                    'bg-green-900 text-green-300': c.status === 'valid',
                    'bg-red-900 text-red-300': c.status === 'revoked',
                    'bg-yellow-900 text-yellow-300': c.status === 'expired',
                  }"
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
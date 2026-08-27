<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useApi } from '../composables/useApi'

const { get, post } = useApi()
const certs = ref<any[]>([])
const users = ref<any[]>([])

onMounted(async () => {
  const [c, u] = await Promise.all([
    get('/certificates'),
    get('/vpn/users'),
  ])
  certs.value = c
  users.value = u
})

function userName(id: number) {
  const u = users.value.find(x => x.id === id)
  return u ? u.common_name : id
}

async function revoke(id: number) {
  if (!confirm('Revoke this certificate?')) return
  await post(`/certificates/${id}/revoke`)
  certs.value = await get('/certificates')
}
</script>

<template>
  <div>
    <h1 class="text-xl font-bold mb-6">Certificates</h1>

    <div class="bg-slate-800 rounded-lg border border-slate-700 overflow-hidden">
      <table class="w-full text-sm">
        <thead class="bg-slate-900">
          <tr>
            <th class="text-left px-4 py-3 text-slate-400">User</th>
            <th class="text-left px-4 py-3 text-slate-400">Serial</th>
            <th class="text-left px-4 py-3 text-slate-400">Type</th>
            <th class="text-left px-4 py-3 text-slate-400">Status</th>
            <th class="text-left px-4 py-3 text-slate-400">Issued</th>
            <th class="text-left px-4 py-3 text-slate-400">Expires</th>
            <th class="text-right px-4 py-3 text-slate-400">Actions</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="c in certs" :key="c.id" class="border-t border-slate-700 hover:bg-slate-700/50">
            <td class="px-4 py-3 text-cyan-300">{{ userName(c.user_id) }}</td>
            <td class="px-4 py-3 font-mono text-xs text-slate-400">{{ c.serial_hex.slice(0, 16) }}...</td>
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
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.issued_at }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.expires_at }}</td>
            <td class="px-4 py-3 text-right">
              <button
                v-if="c.status === 'valid'"
                @click="revoke(c.id)"
                class="px-2 py-1 rounded text-xs bg-red-900 text-red-300 hover:bg-red-700 transition-colors"
              >
                Revoke
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
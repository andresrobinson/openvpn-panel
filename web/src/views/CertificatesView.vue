<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useApi } from '../composables/useApi'
import { useI18n } from '../composables/useI18n'
import { useSetupStore } from '../stores/setup'

const { get, post } = useApi()
const { t } = useI18n()
const setup = useSetupStore()
const certs = ref<any[]>([])
const users = ref<any[]>([])
const q = ref('')
const status = ref('all')
const type = ref('all')
const byExpiry = ref(true)
const error = ref('')

onMounted(async () => {
  const [c, u] = await Promise.all([get('/certificates/'), get('/vpn/users/')])
  certs.value = c
  users.value = u
})

function userName(c: any) {
  if (c.type === 'server') return t('certs.server')
  const u = users.value.find(x => x.id === c.user_id)
  return u ? u.common_name : c.user_id
}

function daysLeft(c: any): number | null {
  const d = new Date(String(c.expires_at).replace(' ', 'T') + 'Z')
  return isNaN(d.getTime()) ? null : Math.floor((d.getTime() - Date.now()) / 86400000)
}

function expiryTone(c: any) {
  const d = daysLeft(c)
  if (c.status === 'revoked' || d === null) return 'text-slate-400'
  if (d < 0 || d <= 7) return 'text-red-400'
  if (d <= 30) return 'text-yellow-400'
  return 'text-slate-400'
}

const rows = computed(() => {
  const needle = q.value.trim().toLowerCase()
  const out = certs.value.filter(c => {
    if (status.value !== 'all' && c.status !== status.value) return false
    if (type.value !== 'all' && c.type !== type.value) return false
    if (!needle) return true
    return String(userName(c)).toLowerCase().includes(needle) || String(c.serial_hex).toLowerCase().includes(needle)
  })
  if (byExpiry.value) out.sort((a, b) => String(a.expires_at).localeCompare(String(b.expires_at)))
  return out
})

const expiring = computed(() => certs.value.filter(c => {
  const d = daysLeft(c)
  return c.type !== 'server' && c.status === 'valid' && d !== null && d <= 30
}).length)

async function revoke(id: number) {
  if (!confirm(t('certs.revoke_confirm'))) return
  error.value = ''
  try {
    await post(`/certificates/${id}/revoke`)
    certs.value = await get('/certificates/')
  } catch (e: any) {
    error.value = e.message
  }
}
</script>

<template>
  <div>
    <div v-if="!setup.pkiCanSign" class="mb-4 rounded border border-yellow-700 bg-yellow-900/30 px-4 py-2 text-sm text-yellow-200">
      {{ t('pki.readonly_banner') }}
    </div>
    <h1 class="text-xl font-bold mb-4">{{ t('certs.title') }}</h1>

    <div v-if="expiring" class="mb-4 rounded border border-yellow-700 bg-yellow-900/30 px-4 py-2 text-sm text-yellow-200">
      {{ t('certs.expiring_warning', { n: expiring }) }}
    </div>
    <p v-if="error" class="text-red-400 text-sm mb-3">{{ error }}</p>

    <div class="flex flex-wrap items-center gap-3 mb-3">
      <input v-model="q" type="search" :placeholder="t('certs.search')"
        class="px-3 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm w-56 focus:border-cyan-500 focus:outline-none" />
      <select v-model="status" class="px-2 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm">
        <option value="all">{{ t('certs.filter_status') }}</option>
        <option value="valid">valid</option>
        <option value="revoked">revoked</option>
        <option value="expired">expired</option>
      </select>
      <select v-model="type" class="px-2 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm">
        <option value="all">{{ t('certs.filter_type') }}</option>
        <option value="client">client</option>
        <option value="server">server</option>
      </select>
      <label class="flex items-center gap-2 text-xs text-slate-400">
        <input type="checkbox" v-model="byExpiry" /> {{ t('certs.sort_expiry') }}
      </label>
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 overflow-x-auto">
      <table class="w-full text-sm">
        <thead class="bg-slate-900">
          <tr>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('certs.user') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('certs.serial') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('certs.type') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('certs.status') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('certs.issued') }}</th>
            <th class="text-left px-4 py-3 text-slate-400">{{ t('certs.expires') }}</th>
            <th class="text-right px-4 py-3 text-slate-400">{{ t('certs.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="c in rows" :key="c.id" class="border-t border-slate-700 hover:bg-slate-700/50">
            <td class="px-4 py-3 text-cyan-300">{{ userName(c) }}</td>
            <td class="px-4 py-3 font-mono text-xs text-slate-400">{{ c.serial_hex.slice(0, 16) }}...</td>
            <td class="px-4 py-3 text-slate-300">{{ c.type }}</td>
            <td class="px-4 py-3">
              <span class="px-2 py-0.5 rounded text-xs"
                :class="c.status === 'valid' ? 'bg-green-900 text-green-300' : c.status === 'revoked' ? 'bg-red-900 text-red-300' : 'bg-yellow-900 text-yellow-300'">
                {{ c.status }}
              </span>
            </td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ c.issued_at }}</td>
            <td class="px-4 py-3 text-xs" :class="expiryTone(c)">
              {{ c.expires_at }}
              <span v-if="c.status !== 'revoked' && daysLeft(c) !== null" class="ml-1">
                ({{ daysLeft(c)! < 0 ? t('certs.expired') : t('certs.days_left', { n: daysLeft(c)! }) }})
              </span>
            </td>
            <td class="px-4 py-3 text-right">
              <button v-if="c.status === 'valid' && c.type !== 'server' && setup.pkiCanSign" @click="revoke(c.id)"
                class="px-2 py-1 rounded text-xs bg-red-900 text-red-300 hover:bg-red-700 transition-colors">{{ t('certs.revoke') }}</button>
            </td>
          </tr>
          <tr v-if="!rows.length">
            <td colspan="7" class="px-4 py-8 text-center text-slate-500">{{ certs.length ? t('certs.no_match') : t('certs.none') }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="expiring" class="text-xs text-slate-500 mt-3">{{ t('certs.renew_hint') }}</p>
  </div>
</template>

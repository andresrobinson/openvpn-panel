<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useUsersStore, useConnectionsStore } from '../stores/users'
import { useI18n } from '../composables/useI18n'
import { useApi } from '../composables/useApi'
import { useSetupStore } from '../stores/setup'
import QrCode from '../components/QrCode.vue'

const store = useUsersStore()
const conns = useConnectionsStore()
const { t } = useI18n()
const { get, post } = useApi()
const setup = useSetupStore()
const showForm = ref(false)
const newName = ref('')
const newUser = ref('')
const newPass = ref('')
const error = ref('')
const creating = ref(false)

const share = ref<null | { name: string; url: string; left: number }>(null)
let shareTimer: any = null

async function shareLink(u: any) {
  error.value = ''
  try {
    const r: any = await post(`/vpn/users/${u.id}/share`)
    share.value = { name: u.common_name, url: window.location.origin + r.path, left: r.expires_in }
    clearInterval(shareTimer)
    shareTimer = setInterval(() => {
      if (!share.value || --share.value.left <= 0) { share.value = null; clearInterval(shareTimer) }
    }, 1000)
  } catch (e: any) {
    error.value = e.message
  }
}
function closeShare() { share.value = null; clearInterval(shareTimer) }

const q = ref('')
const statusFilter = ref<'all' | 'active' | 'disabled'>('all')
const selected = ref<Set<number>>(new Set())
const lastSeen = ref<Record<string, string>>({})
const outcome = ref<null | { name: string; notes: string[]; connected: boolean; msg: string }>(null)

onMounted(async () => {
  store.fetchUsers()
  conns.fetchActive()
  try { lastSeen.value = await get('/usage/last-seen') } catch {}
})

const connectedNames = computed(() => new Set(conns.active.map((c: any) => c.common_name)))

const showReplaced = ref(false)
const stem = (cn: string) => cn.replace(/-r\d{8}$/, '')
// A disabled user is "replaced" when a renewed successor (name-rYYYYMMDD) exists.
const replacedIds = computed(() => {
  const succ = new Set(store.users.filter((u: any) => /-r\d{8}$/.test(u.common_name) && u.enabled).map((u: any) => stem(u.common_name)))
  return new Set(store.users.filter((u: any) => !u.enabled && succ.has(stem(u.common_name))).map((u: any) => u.id))
})

const rows = computed(() => {
  const needle = q.value.trim().toLowerCase()
  return store.users.filter((u: any) => {
    if (!showReplaced.value && replacedIds.value.has(u.id)) return false
    if (statusFilter.value === 'active' && !u.enabled) return false
    if (statusFilter.value === 'disabled' && u.enabled) return false
    if (!needle) return true
    return [u.common_name, u.username, u.email].some((v: string) => (v || '').toLowerCase().includes(needle))
  })
})

function seen(cn: string) {
  if (connectedNames.value.has(cn)) return t('users.online')
  const v = lastSeen.value[cn]
  if (!v) return t('users.never')
  if (v === 'now') return t('users.online')
  const d = new Date(v.replace(' ', 'T') + 'Z')
  return isNaN(d.getTime()) ? v : d.toLocaleString()
}

const allSelected = computed(() => rows.value.length > 0 && rows.value.every((u: any) => selected.value.has(u.id)))
function toggleAll() {
  selected.value = allSelected.value ? new Set() : new Set(rows.value.map((u: any) => u.id))
}
function toggleOne(id: number) {
  const s = new Set(selected.value)
  s.has(id) ? s.delete(id) : s.add(id)
  selected.value = s
}

async function create() {
  if (!newName.value) return
  error.value = ''
  creating.value = true
  try {
    await store.createUser({ common_name: newName.value, username: newUser.value, password: newPass.value })
    newName.value = ''
    newUser.value = ''
    newPass.value = ''
    showForm.value = false
  } catch (e: any) {
    error.value = e.message || 'create failed'
  } finally {
    creating.value = false
  }
}

async function downloadOvpn(id: number, name: string) {
  const token = localStorage.getItem('token')
  error.value = ''
  try {
    const res = await fetch(`/api/vpn/users/${id}/download`, { headers: { Authorization: `Bearer ${token}` } })
    if (!res.ok) {
      let msg = t('users.download_failed')
      try { const d = await res.json(); if (d.error) msg = d.error } catch {}
      throw new Error(msg)
    }
    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `${name}.ovpn`
    a.click()
    URL.revokeObjectURL(url)
  } catch (e: any) {
    error.value = e.message
  }
}

async function toggleUser(id: number, enabled: boolean) {
  try { await store.toggleUser(id, enabled) } catch (e: any) { error.value = e.message }
}

async function deleteUser(id: number) {
  if (!confirm(t('users.delete_confirm'))) return
  try { await store.deleteUser(id) } catch (e: any) { error.value = e.message }
}

// Revoke keeps the user but blocks the certificate; the result of each step is shown.
async function revoke(u: any) {
  if (!confirm(t('users.revoke_confirm', { name: u.common_name }))) return
  error.value = ''
  outcome.value = null
  try {
    const res: any = await store.revokeUser(u.id)
    outcome.value = { name: u.common_name, notes: res.notes || [], connected: (res.notes || []).some((n: string) => n.includes('still connected')), msg: '' }
  } catch (e: any) {
    error.value = e.message
  }
}

async function renew(u: any) {
  if (!confirm(t('users.renew_confirm', { name: u.common_name }))) return
  error.value = ''
  outcome.value = null
  try {
    const res: any = await post(`/vpn/users/${u.id}/renew`)
    await store.fetchUsers()
    outcome.value = { name: u.common_name, notes: [t('users.renewed_as', { name: res.new }), ...(res.notes || [])], connected: (res.notes || []).some((n: string) => n.includes('still connected')), msg: '' }
  } catch (e: any) {
    error.value = e.message
    await store.fetchUsers()
  }
}

async function disconnectNow() {
  if (!outcome.value) return
  try {
    await post('/connections/disconnect', { common_name: outcome.value.name })
    outcome.value.msg = t('conns.disconnected_ok', { name: outcome.value.name })
    outcome.value.connected = false
  } catch (e: any) {
    outcome.value.msg = e.message
  }
}

async function bulk(kind: 'disable' | 'delete') {
  const ids = [...selected.value]
  if (!ids.length) return
  if (!confirm(t(kind === 'delete' ? 'users.bulk_delete_confirm' : 'users.bulk_disable_confirm', { n: ids.length }))) return
  error.value = ''
  const failed: string[] = []
  for (const id of ids) {
    try { kind === 'delete' ? await store.deleteUser(id) : await store.toggleUser(id, false) }
    catch (e: any) { failed.push(e.message) }
  }
  selected.value = new Set()
  if (failed.length) error.value = failed.join(' | ')
}
</script>

<template>
  <div>
    <div v-if="!setup.pkiCanSign" class="mb-4 rounded border border-yellow-700 bg-yellow-900/30 px-4 py-2 text-sm text-yellow-200">
      {{ t('pki.readonly_banner') }}
    </div>
    <div class="flex flex-wrap items-center justify-between gap-3 mb-4">
      <h1 class="text-xl font-bold">{{ t('users.title') }}</h1>
      <button
        v-if="setup.pkiCanSign"
        @click="showForm = !showForm"
        class="px-3 py-1.5 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 transition-colors"
      >
        {{ showForm ? t('users.cancel') : t('users.add') }}
      </button>
    </div>

    <div v-if="showForm" class="bg-slate-800 rounded-lg border border-slate-700 p-4 mb-6">
      <form @submit.prevent="create" class="flex flex-wrap gap-3 items-end">
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('users.common_name') }}</label>
          <input v-model="newName" type="text" class="px-3 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('users.username') }}</label>
          <input v-model="newUser" type="text" class="px-3 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('users.password') }}</label>
          <input v-model="newPass" type="text" class="px-3 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none" />
        </div>
        <button type="submit" :disabled="creating"
          class="px-3 py-1.5 rounded bg-green-600 text-white text-sm hover:bg-green-500 disabled:opacity-50 transition-colors">
          {{ creating ? t('users.creating') : t('users.create') }}
        </button>
      </form>
    </div>

    <p v-if="error" class="text-red-400 text-sm mb-3">{{ error }}</p>

    <div v-if="share" class="mb-4 rounded-lg border border-cyan-800 bg-slate-800 p-4">
      <div class="flex items-start justify-between">
        <h2 class="text-sm font-semibold text-cyan-300">{{ t('users.share_title', { name: share.name }) }}</h2>
        <button class="text-xs text-slate-400 hover:text-white" @click="closeShare">&times;</button>
      </div>
      <div class="mt-3 flex flex-wrap gap-4 items-start">
        <QrCode :text="share.url" />
        <div class="text-xs text-slate-300 space-y-2 max-w-md">
          <p>{{ t('users.share_help') }}</p>
          <code class="block break-all rounded bg-slate-900 p-2 text-cyan-300">{{ share.url }}</code>
          <p class="text-yellow-400">{{ t('users.share_expires', { n: Math.ceil(share.left / 60) }) }}</p>
        </div>
      </div>
    </div>

    <div v-if="outcome" class="mb-4 rounded-lg border border-slate-700 bg-slate-800 p-4">
      <div class="flex items-start justify-between">
        <h2 class="text-sm font-semibold text-green-400">{{ t('users.revoked_title', { name: outcome.name }) }}</h2>
        <button class="text-xs text-slate-400 hover:text-white" @click="outcome = null">&times;</button>
      </div>
      <ul class="mt-2 text-xs text-slate-300 space-y-1">
        <li v-for="n in outcome.notes" :key="n">✓ {{ n }}</li>
        <li v-if="!outcome.notes.length">✓ {{ t('users.revoked_plain') }}</li>
      </ul>
      <p class="text-xs text-slate-500 mt-2">{{ t('users.revoked_hint') }}</p>
      <div v-if="outcome.connected" class="mt-3">
        <button @click="disconnectNow" class="px-3 py-1.5 rounded bg-red-700 text-white text-xs hover:bg-red-600">{{ t('conns.disconnect_now') }}</button>
      </div>
      <p v-if="outcome.msg" class="text-xs text-cyan-300 mt-2">{{ outcome.msg }}</p>
    </div>

    <div class="flex flex-wrap items-center gap-3 mb-3">
      <input v-model="q" type="search" :placeholder="t('users.search')"
        class="px-3 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm w-56 focus:border-cyan-500 focus:outline-none" />
      <select v-model="statusFilter" class="px-2 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm">
        <option value="all">{{ t('users.filter_all') }}</option>
        <option value="active">{{ t('users.active') }}</option>
        <option value="disabled">{{ t('users.disabled') }}</option>
      </select>
      <label v-if="replacedIds.size" class="flex items-center gap-2 text-xs text-slate-400">
        <input type="checkbox" v-model="showReplaced" /> {{ t('users.show_replaced', { n: replacedIds.size }) }}
      </label>
      <template v-if="selected.size">
        <span class="text-xs text-slate-400">{{ t('users.selected', { n: selected.size }) }}</span>
        <button @click="bulk('disable')" class="px-2 py-1 rounded text-xs bg-slate-700 text-slate-200 hover:bg-slate-600">{{ t('users.bulk_disable') }}</button>
        <button v-if="setup.pkiCanSign" @click="bulk('delete')" class="px-2 py-1 rounded text-xs bg-red-900 text-red-300 hover:bg-red-700">{{ t('users.bulk_delete') }}</button>
      </template>
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 overflow-x-auto">
      <table class="w-full text-sm">
        <thead class="bg-slate-900">
          <tr>
            <th class="px-4 py-3 w-8"><input type="checkbox" :checked="allSelected" @change="toggleAll" /></th>
            <th class="text-left px-4 py-3 text-slate-400 font-medium">{{ t('users.common_name') }}</th>
            <th class="text-left px-4 py-3 text-slate-400 font-medium">{{ t('users.username') }}</th>
            <th class="text-left px-4 py-3 text-slate-400 font-medium">{{ t('users.status') }}</th>
            <th class="text-left px-4 py-3 text-slate-400 font-medium">{{ t('users.last_seen') }}</th>
            <th class="text-left px-4 py-3 text-slate-400 font-medium">{{ t('users.created') }}</th>
            <th class="text-right px-4 py-3 text-slate-400 font-medium">{{ t('users.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="u in rows" :key="u.id" class="border-t border-slate-700 hover:bg-slate-700/50">
            <td class="px-4 py-3"><input type="checkbox" :checked="selected.has(u.id)" @change="toggleOne(u.id)" /></td>
            <td class="px-4 py-3">
              <router-link :to="`/users/${u.id}`" class="text-cyan-300 hover:underline">{{ u.common_name }}</router-link>
            </td>
            <td class="px-4 py-3 text-slate-300">{{ u.username || '-' }}</td>
            <td class="px-4 py-3">
              <span class="px-2 py-0.5 rounded text-xs" :class="u.enabled ? 'bg-green-900 text-green-300' : 'bg-red-900 text-red-300'">
                {{ u.enabled ? t('users.active') : t('users.disabled') }}
              </span>
            </td>
            <td class="px-4 py-3 text-xs" :class="connectedNames.has(u.common_name) ? 'text-green-400' : 'text-slate-400'">{{ seen(u.common_name) }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ u.created_at }}</td>
            <td class="px-4 py-3 text-right whitespace-nowrap">
              <button v-if="setup.pkiCanSign" @click="downloadOvpn(u.id, u.common_name)"
                class="px-2 py-1 rounded text-xs bg-cyan-700 text-cyan-200 hover:bg-cyan-600 mr-1 transition-colors">.ovpn</button>
              <button v-if="setup.pkiCanSign && u.enabled" @click="shareLink(u)"
                class="px-2 py-1 rounded text-xs bg-cyan-900 text-cyan-200 hover:bg-cyan-700 mr-1 transition-colors" :title="t('users.share_help')">QR</button>
              <button @click="toggleUser(u.id, !u.enabled)"
                class="px-2 py-1 rounded text-xs bg-slate-700 text-slate-300 hover:bg-cyan-700 hover:text-white mr-1 transition-colors">
                {{ u.enabled ? t('users.disable') : t('users.enable') }}
              </button>
              <button v-if="setup.pkiCanSign && u.enabled" @click="renew(u)"
                class="px-2 py-1 rounded text-xs bg-slate-700 text-slate-200 hover:bg-slate-600 mr-1 transition-colors" :title="t('users.renew_help')">{{ t('users.renew') }}</button>
              <button v-if="setup.pkiCanSign" @click="revoke(u)"
                class="px-2 py-1 rounded text-xs bg-yellow-900 text-yellow-300 hover:bg-yellow-700 mr-1 transition-colors">{{ t('users.revoke') }}</button>
              <button v-if="setup.pkiCanSign" @click="deleteUser(u.id)"
                class="px-2 py-1 rounded text-xs bg-red-900 text-red-300 hover:bg-red-700 transition-colors">{{ t('users.delete') }}</button>
            </td>
          </tr>
          <tr v-if="!rows.length">
            <td colspan="7" class="px-4 py-8 text-center text-slate-500">
              {{ store.users.length ? t('users.no_match') : t('users.none') }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useUsersStore } from '../stores/users'
import { useI18n } from '../composables/useI18n'
import { useSetupStore } from '../stores/setup'

const store = useUsersStore()
const { t } = useI18n()
const setup = useSetupStore()
const showForm = ref(false)
const newName = ref('')
const newUser = ref('')
const newPass = ref('')
const error = ref('')
const creating = ref(false)

onMounted(() => store.fetchUsers())

async function create() {
  if (!newName.value) return
  error.value = ''
  creating.value = true
  try {
    await store.createUser({
      common_name: newName.value,
      username: newUser.value,
      password: newPass.value,
    })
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
  try {
    const res = await fetch(`/api/vpn/users/${id}/download`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    if (!res.ok) throw new Error('download failed')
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
  try {
    await store.toggleUser(id, enabled)
  } catch (e: any) {
    error.value = e.message
  }
}

async function deleteUser(id: number) {
  if (!confirm(t('users.delete_confirm'))) return
  try {
    await store.deleteUser(id)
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
    <div class="flex items-center justify-between mb-6">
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
      <form @submit.prevent="create" class="flex gap-3 items-end">
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('users.common_name') }}</label>
          <input
            v-model="newName"
            type="text"
            class="px-3 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('users.username') }}</label>
          <input
            v-model="newUser"
            type="text"
            class="px-3 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">{{ t('users.password') }}</label>
          <input
            v-model="newPass"
            type="text"
            class="px-3 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
          />
        </div>
        <button
          type="submit"
          :disabled="creating"
          class="px-3 py-1.5 rounded bg-green-600 text-white text-sm hover:bg-green-500 disabled:opacity-50 transition-colors"
        >
          {{ creating ? t('users.creating') : t('users.create') }}
        </button>
      </form>
      <p v-if="error" class="text-red-400 text-xs mt-2">{{ error }}</p>
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 overflow-hidden">
      <table class="w-full text-sm">
        <thead class="bg-slate-900">
          <tr>
            <th class="text-left px-4 py-3 text-slate-400 font-medium">{{ t('users.common_name') }}</th>
            <th class="text-left px-4 py-3 text-slate-400 font-medium">{{ t('users.username') }}</th>
            <th class="text-left px-4 py-3 text-slate-400 font-medium">{{ t('users.status') }}</th>
            <th class="text-left px-4 py-3 text-slate-400 font-medium">{{ t('users.created') }}</th>
            <th class="text-right px-4 py-3 text-slate-400 font-medium">{{ t('users.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="u in store.users"
            :key="u.id"
            class="border-t border-slate-700 hover:bg-slate-700/50"
          >
            <td class="px-4 py-3">
              <router-link :to="`/users/${u.id}`" class="text-cyan-300 hover:underline">
                {{ u.common_name }}
              </router-link>
            </td>
            <td class="px-4 py-3 text-slate-300">{{ u.username || '-' }}</td>
            <td class="px-4 py-3">
              <span
                class="px-2 py-0.5 rounded text-xs"
                :class="u.enabled ? 'bg-green-900 text-green-300' : 'bg-red-900 text-red-300'"
              >
                {{ u.enabled ? t('users.active') : t('users.disabled') }}
              </span>
            </td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ u.created_at }}</td>
            <td class="px-4 py-3 text-right">
              <button
                v-if="setup.pkiCanSign"
                @click="downloadOvpn(u.id, u.common_name)"
                class="px-2 py-1 rounded text-xs bg-cyan-700 text-cyan-200 hover:bg-cyan-600 mr-1 transition-colors"
              >
                .ovpn
              </button>
              <button
                @click="toggleUser(u.id, !u.enabled)"
                class="px-2 py-1 rounded text-xs bg-slate-700 text-slate-300 hover:bg-cyan-700 hover:text-white mr-1 transition-colors"
              >
                {{ u.enabled ? t('users.disable') : t('users.enable') }}
              </button>
              <button
                v-if="setup.pkiCanSign"
                @click="deleteUser(u.id)"
                class="px-2 py-1 rounded text-xs bg-red-900 text-red-300 hover:bg-red-700 transition-colors"
              >
                {{ t('users.delete') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useUsersStore } from '../stores/users'
import { useI18n } from '../composables/useI18n'

const store = useUsersStore()
const { t } = useI18n()
const showForm = ref(false)
const newName = ref('')
const newUser = ref('')
const newPass = ref('')

onMounted(() => store.fetchUsers())

async function create() {
  if (!newName.value) return
  await store.createUser({
    common_name: newName.value,
    username: newUser.value,
    password: newPass.value,
  })
  newName.value = ''
  newUser.value = ''
  newPass.value = ''
  showForm.value = false
}
</script>

<template>
  <div>
    <div class="flex items-center justify-between mb-6">
      <h1 class="text-xl font-bold">{{ t('users.title') }}</h1>
      <button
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
          class="px-3 py-1.5 rounded bg-green-600 text-white text-sm hover:bg-green-500 transition-colors"
        >
          {{ t('users.create') }}
        </button>
      </form>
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
                @click="store.toggleUser(u.id, !u.enabled)"
                class="px-2 py-1 rounded text-xs bg-slate-700 text-slate-300 hover:bg-cyan-700 hover:text-white mr-1 transition-colors"
              >
                {{ u.enabled ? t('users.disable') : t('users.enable') }}
              </button>
              <button
                @click="store.deleteUser(u.id)"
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
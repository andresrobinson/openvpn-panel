<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useApi } from '../composables/useApi'

const { get, post, del } = useApi()
const admins = ref<any[]>([])
const newAdmin = ref('')
const newPass = ref('')

onMounted(() => fetchAdmins())

async function fetchAdmins() {
  admins.value = await get('/admin/users')
}

async function add() {
  if (!newAdmin.value || !newPass.value) return
  await post('/admin/users', { username: newAdmin.value, password: newPass.value })
  newAdmin.value = ''
  newPass.value = ''
  await fetchAdmins()
}

async function remove(id: number) {
  if (!confirm('Delete this admin?')) return
  await del(`/admin/users/${id}`)
  await fetchAdmins()
}
</script>

<template>
  <div>
    <h1 class="text-xl font-bold mb-6">Admin Users</h1>

    <div class="bg-slate-800 rounded-lg border border-slate-700 p-4 mb-6 max-w-md">
      <form @submit.prevent="add" class="flex gap-2">
        <div class="flex-1">
          <input
            v-model="newAdmin"
            type="text"
            class="w-full px-3 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            placeholder="Username"
          />
        </div>
        <div class="flex-1">
          <input
            v-model="newPass"
            type="password"
            class="w-full px-3 py-1.5 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            placeholder="Password"
          />
        </div>
        <button
          type="submit"
          class="px-3 py-1.5 rounded bg-green-600 text-white text-sm hover:bg-green-500 transition-colors"
        >
          Add
        </button>
      </form>
    </div>

    <div class="bg-slate-800 rounded-lg border border-slate-700 overflow-hidden">
      <table class="w-full text-sm">
        <thead class="bg-slate-900">
          <tr>
            <th class="text-left px-4 py-3 text-slate-400">ID</th>
            <th class="text-left px-4 py-3 text-slate-400">Username</th>
            <th class="text-left px-4 py-3 text-slate-400">Role</th>
            <th class="text-left px-4 py-3 text-slate-400">Created</th>
            <th class="text-right px-4 py-3 text-slate-400">Actions</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="a in admins" :key="a.id" class="border-t border-slate-700">
            <td class="px-4 py-3 text-slate-400">{{ a.id }}</td>
            <td class="px-4 py-3 text-cyan-300">{{ a.username }}</td>
            <td class="px-4 py-3 text-slate-400">{{ a.role }}</td>
            <td class="px-4 py-3 text-slate-400 text-xs">{{ a.created_at }}</td>
            <td class="px-4 py-3 text-right">
              <button
                @click="remove(a.id)"
                class="px-2 py-1 rounded text-xs bg-red-900 text-red-300 hover:bg-red-700 transition-colors"
              >
                Delete
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
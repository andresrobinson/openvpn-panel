<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { useApi } from '../composables/useApi'

const { get, put } = useApi()
const settings = ref<Record<string, string>>({})

onMounted(async () => {
  settings.value = await get('/settings')
})

async function save() {
  await put('/settings', settings.value)
}
</script>

<template>
  <div>
    <h1 class="text-xl font-bold mb-6">Settings</h1>

    <div class="bg-slate-800 rounded-lg border border-slate-700 p-6 max-w-lg">
      <div class="space-y-4">
        <div>
          <label class="block text-xs text-slate-400 mb-1">Server Host</label>
          <input
            v-model="settings.server_host"
            type="text"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            placeholder="vpn.example.com"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">Server Port</label>
          <input
            v-model="settings.server_port"
            type="text"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            placeholder="1194"
          />
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">Protocol</label>
          <select
            v-model="settings.protocol"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
          >
            <option value="udp">UDP</option>
            <option value="tcp">TCP</option>
          </select>
        </div>
        <div>
          <label class="block text-xs text-slate-400 mb-1">DNS Servers</label>
          <input
            v-model="settings.dns_servers"
            type="text"
            class="w-full px-3 py-2 rounded bg-slate-700 border border-slate-600 text-white text-sm focus:border-cyan-500 focus:outline-none"
            placeholder="8.8.8.8, 1.1.1.1"
          />
        </div>
        <button
          @click="save"
          class="px-4 py-2 rounded bg-cyan-600 text-white text-sm hover:bg-cyan-500 transition-colors"
        >
          Save Settings
        </button>
      </div>
    </div>
  </div>
</template>